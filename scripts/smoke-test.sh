#!/usr/bin/env bash
set -euo pipefail

API_URL="${API_URL:-http://localhost:8080}"
EVENT_ID="smoke-$(date +%s)"
BODY="{\"event_id\":\"${EVENT_ID}\",\"event_type\":\"level_completed\",\"user_id\":\"user-smoke\",\"game_id\":\"test-game\",\"platform\":\"android\",\"country\":\"KR\",\"occurred_at\":\"$(date -u +%Y-%m-%dT%H:%M:%SZ)\",\"payload\":{\"level\":10}}"

echo "[1/3] Checking API readiness"
curl --fail --silent --show-error "${API_URL}/health/ready"
echo

echo "[2/3] Publishing ${EVENT_ID}"
STATUS="$(curl --silent --show-error --output /tmp/log-api-response.json --write-out '%{http_code}' \
  -X POST "${API_URL}/api/v1/logs" -H 'Content-Type: application/json' -d "${BODY}")"
cat /tmp/log-api-response.json
test "${STATUS}" = "202"

echo "[3/3] Reading event from Kafka"
FOUND="$(docker compose exec -T kafka /opt/kafka/bin/kafka-console-consumer.sh \
  --bootstrap-server kafka:9092 --topic game-logs --from-beginning \
  --timeout-ms 10000 --property print.value=true 2>/dev/null | grep -F "${EVENT_ID}" || true)"
test -n "${FOUND}"
echo "${FOUND}"
echo "Smoke test passed"

