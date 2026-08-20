$ErrorActionPreference = "Stop"
$apiUrl = if ($env:API_URL) { $env:API_URL } else { "http://localhost:8080" }
$eventId = "smoke-$([DateTimeOffset]::UtcNow.ToUnixTimeSeconds())"
$body = @{
    event_id = $eventId
    event_type = "level_completed"
    user_id = "user-smoke"
    game_id = "test-game"
    platform = "windows"
    country = "KR"
    occurred_at = [DateTime]::UtcNow.ToString("o")
    payload = @{ level = 10 }
} | ConvertTo-Json -Depth 4 -Compress

Write-Host "[1/3] Checking API readiness"
Invoke-RestMethod "$apiUrl/health/ready" | ConvertTo-Json -Compress

Write-Host "[2/3] Publishing $eventId"
$response = Invoke-RestMethod -Method Post -Uri "$apiUrl/api/v1/logs" -ContentType "application/json" -Body $body
$response | ConvertTo-Json -Compress

Write-Host "[3/3] Reading event from Kafka"
$previousErrorActionPreference = $ErrorActionPreference
$ErrorActionPreference = "Continue"
$messages = docker compose exec -T kafka /opt/kafka/bin/kafka-console-consumer.sh --bootstrap-server kafka:9092 --topic game-logs --from-beginning --timeout-ms 10000 2>$null
$ErrorActionPreference = $previousErrorActionPreference
if (-not ($messages | Select-String -SimpleMatch $eventId)) {
    throw "Event $eventId was not found in Kafka"
}
Write-Host ($messages | Select-String -SimpleMatch $eventId)
Write-Host "Smoke test passed"
