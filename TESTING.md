# GameOps Analytics Pipeline 테스트 가이드

이 문서는 처음 실행하는 사람도 로컬 환경에서 이벤트 수집, Kafka 적재, PostgreSQL 저장, 지표 계산과 장애 복구를 순서대로 확인할 수 있도록 작성했습니다.

## 1. 준비물

- Docker Desktop
- Docker Compose v2
- PowerShell 7 또는 Bash
- Python 3.10 이상: 샘플 이벤트 생성에만 사용
- 선택 사항: Go 1.23, Terraform 1.6 이상

Docker Desktop에 최소 4GB 이상의 메모리를 할당하는 것을 권장합니다. AWS 리소스를 생성하지 않아도 로컬 테스트 전체를 수행할 수 있습니다.

## 2. 전체 서비스 실행

저장소 루트에서 실행합니다.

```powershell
docker compose up --build -d
docker compose ps
```

정상 상태:

- `api`: healthy
- `kafka`: healthy
- `postgres`: healthy
- `analytics-consumer`: running
- `kafka-init`: exited (0). 토픽을 만든 뒤 종료되는 정상 동작입니다.

준비 상태를 확인합니다.

```powershell
Invoke-RestMethod http://localhost:8080/health/live
Invoke-RestMethod http://localhost:8080/health/ready
```

두 요청에서 각각 `ok`, `ready`가 반환되어야 합니다.

## 3. 자동 스모크 테스트

Windows PowerShell:

```powershell
.\scripts\smoke-test.ps1
```

macOS, Linux 또는 Git Bash:

```bash
./scripts/smoke-test.sh
```

스크립트는 API 준비 상태 확인, 고유 이벤트 발행, Kafka 토픽에서 동일한 `event_id` 확인을 수행합니다.

## 4. 분석용 샘플 데이터 생성

```powershell
python .\scripts\generate-sample-events.py
```

이 스크립트는 다음 검증을 위해 가상 사용자 10명의 8일 이벤트를 생성합니다.

- D0 사용자 10명
- D1 재방문 사용자 7명
- D7 재방문 사용자 4명
- 결제 사용자 3명
- 세션 종료 이벤트와 이용 시간

Consumer가 처리할 시간을 3~5초 정도 준 뒤 저장 건수를 확인합니다.

```powershell
docker compose exec postgres psql -U gameops -d gameops -c "SELECT COUNT(*) FROM game_events;"
```

## 5. 주요 지표 확인

### DAU, 결제 전환율, ARPDAU, ARPPU와 평균 세션 시간

```powershell
docker compose exec postgres psql -U gameops -d gameops -c "SELECT * FROM daily_game_metrics ORDER BY metric_date;"
```

### WAU

```powershell
docker compose exec postgres psql -U gameops -d gameops -c "SELECT * FROM weekly_active_users ORDER BY week_start;"
```

### D1·D7 리텐션

```powershell
docker compose exec postgres psql -U gameops -d gameops -c "SELECT * FROM retention_metrics ORDER BY cohort_date;"
```

샘플 데이터의 첫 코호트는 대략 D1 70%, D7 40%가 나와야 합니다. 현재 날짜와 주 경계에 따라 WAU 행은 둘로 나뉠 수 있습니다.

## 6. 중복 제거 검증

샘플 생성기를 한 번 더 실행합니다.

```powershell
python .\scripts\generate-sample-events.py
docker compose exec postgres psql -U gameops -d gameops -c "SELECT event_id, COUNT(*) FROM game_events GROUP BY event_id HAVING COUNT(*) > 1;"
```

결과가 0행이면 `event_id` 기본키와 `ON CONFLICT DO NOTHING`을 통한 멱등 처리가 정상입니다. Kafka에는 재전송 이벤트가 존재할 수 있지만 분석 저장소에서는 한 번만 반영됩니다.

## 7. 입력 검증 테스트

필수 필드가 빠진 요청은 `400 Bad Request`여야 합니다.

```powershell
$body = '{"event_id":"invalid-1"}'
try {
  Invoke-WebRequest -Method Post -Uri http://localhost:8080/api/v1/logs -ContentType application/json -Body $body
} catch {
  $_.Exception.Response.StatusCode.value__
}
```

예상 결과: `400`

## 8. Kafka 장애 테스트

```powershell
docker compose stop kafka
```

Kafka가 중지된 상태에서 이벤트를 발행하면 producer timeout 후 `503 Service Unavailable`이 반환되어야 합니다. API가 저장하지 못한 이벤트를 성공으로 응답하지 않는지 확인하는 테스트입니다.

복구:

```powershell
docker compose start kafka
docker compose up -d kafka-init api analytics-consumer
docker compose ps
```

## 9. Consumer 장애와 재처리 테스트

Consumer만 중지한 뒤 이벤트를 발행합니다.

```powershell
docker compose stop analytics-consumer
python .\scripts\generate-sample-events.py --run-id recovery-001
docker compose start analytics-consumer
docker compose logs -f --tail 30 analytics-consumer
```

Consumer가 다시 시작된 뒤 미처리 Kafka offset부터 읽고, 로그에 `inserted=True`가 표시되어야 합니다. 저장 결과를 확인합니다.

```powershell
docker compose exec postgres psql -U gameops -d gameops -c "SELECT COUNT(*) FROM game_events WHERE event_id LIKE 'recovery-001-%';"
```

결과가 `34`이면 Consumer 장애 중 Kafka에 쌓인 새 이벤트가 복구 후 모두 저장된 것입니다. 같은 명령으로 이벤트를 한 번 더 발행하면 로그가 `inserted=False`로 표시되어 중복 방지도 함께 확인할 수 있습니다.

## 10. 데이터 영속성 테스트

```powershell
docker compose down
docker compose up -d
docker compose exec postgres psql -U gameops -d gameops -c "SELECT COUNT(*) FROM game_events;"
```

기존 건수가 유지되면 Kafka와 PostgreSQL named volume이 정상적으로 보존된 것입니다.

초기화가 필요할 때만 다음 명령을 사용합니다.

```powershell
docker compose down -v
```

`-v`는 Kafka와 PostgreSQL 데이터를 모두 삭제하므로 필요한 데이터가 없는지 확인한 뒤 실행해야 합니다.

## 11. 코드 테스트와 정적 검증

Go가 설치된 경우:

```powershell
go test -race ./...
go vet ./...
```

Terraform이 설치된 경우 AWS 리소스를 만들지 않고 검증합니다.

```powershell
terraform -chdir=terraform fmt -check -recursive
terraform -chdir=terraform init -backend=false
terraform -chdir=terraform validate
```

`terraform apply`는 NAT Gateway와 MSK 등 유료 리소스를 생성하므로 로컬 검증 단계에서는 실행하지 않습니다.

## 12. 종료

데이터를 보존하면서 종료:

```powershell
docker compose down
```

모든 로컬 데이터를 삭제하면서 종료:

```powershell
docker compose down -v
```

## 문제 해결: Consumer가 Snappy 오류로 재시작할 때

다음 오류가 보이면 Kafka 메시지의 Snappy 압축을 해제하는 라이브러리가 없는 이전 Consumer 이미지가 실행 중인 것입니다.

```text
UnsupportedCodecError: Libraries for snappy compression codec not found
```

최신 이미지로 Consumer만 다시 빌드합니다.

```powershell
docker compose build --no-cache analytics-consumer
docker compose up -d analytics-consumer
docker compose logs -f --tail 50 analytics-consumer
```

`event processed` 로그가 출력되면 기존 Kafka 메시지부터 정상적으로 처리되는 상태입니다.

## 문제 해결: Windows에서 kafka-init이 Exited (2)일 때

다음 오류는 Windows CRLF 줄바꿈이 Linux 셸 스크립트에 들어갔을 때 발생합니다.

```text
/scripts/create-topics.sh: line 2: set: pipefail
: invalid option name
```

`.gitattributes`가 `*.sh`의 LF 줄바꿈을 강제하며, `kafka-init`도 실행 직전에 CR 문자를 제거합니다. 따라서 Windows Runner의 기존 작업 폴더에 CRLF 파일이 남은 경우에도 실행할 수 있습니다. Git에 처음 반영할 때 다음 명령을 실행합니다.

```powershell
git add --renormalize .
git commit -m "fix: preserve LF for container shell scripts"
git push origin main
```
