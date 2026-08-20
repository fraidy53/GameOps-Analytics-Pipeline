# GameOps Analytics Pipeline

모바일 게임의 가상 이벤트를 Go API로 수집하고 Kafka에 비동기로 적재한 뒤, Python Consumer가 PostgreSQL에 정제·저장하여 DAU, WAU, D1·D7 리텐션, 결제 전환율과 ARPDAU 등의 운영 지표를 계산하는 개인 데이터 파이프라인 프로젝트입니다.

회사 또는 실제 게임의 데이터는 사용하지 않으며, 저장소에 포함된 샘플 생성기가 만든 가상 이벤트만 사용합니다.

## 핵심 기능

- JSON 게임 이벤트 수집과 엄격한 입력 검증
- Kafka 기반 비동기 적재와 사용자 단위 파티션 순서 보장
- PostgreSQL 원본 이벤트 저장 및 `event_id` 기반 중복 제거
- DAU·WAU·D1/D7 리텐션·결제 전환율·ARPDAU·ARPPU 계산
- 평균 세션 시간 집계
- Kafka·Consumer 장애 후 offset 기반 재처리
- Docker Compose 로컬 실행 및 PowerShell/Bash Smoke test
- AWS ECS Fargate·Amazon MSK 기반 운영 확장 설계와 Terraform 코드

## 기술 스택

| 영역 | 기술 |
|---|---|
| Event API | Go 1.23, net/http, franz-go |
| Streaming | Apache Kafka 3.9, KRaft |
| Analytics | Python 3.12, kafka-python-ng, psycopg |
| Storage | PostgreSQL 16, SQL View |
| Local Infra | Docker, Docker Compose |
| Cloud Design | AWS ALB, ECS Fargate, Amazon MSK, S3, Athena, OpenSearch |
| IaC | Terraform |

## 데이터 흐름

```mermaid
flowchart LR
    Client["가상 게임 클라이언트"] -->|"POST /api/v1/logs"| API["Go Event API"]
    API -->|"acks=all · user_id key"| Kafka["Kafka game-logs"]
    Kafka --> Consumer["Python Analytics Consumer"]
    Consumer -->|"event_id 멱등 저장"| Postgres[("PostgreSQL")]
    Postgres --> Views["DAU · WAU · Retention · Revenue Views"]
    Views --> Query["SQL 조회 · 대시보드 확장"]
```

API는 Kafka가 메시지를 확인한 뒤 `202 Accepted`를 반환합니다. Kafka 장애나 timeout이 발생하면 `503 Service Unavailable`을 반환해 저장되지 않은 이벤트를 성공으로 처리하지 않습니다.

Consumer는 PostgreSQL 저장이 끝난 후 Kafka offset을 commit합니다. 같은 이벤트가 다시 전달되어도 `event_id` 기본키와 `ON CONFLICT DO NOTHING`으로 분석 결과에 한 번만 반영합니다.

## 빠른 실행

### 준비물

- Docker Desktop
- Docker Compose v2
- Python 3.10 이상: 샘플 이벤트 생성용
- 권장 여유 메모리 4GB 이상

### 서비스 시작

```bash
docker compose up --build -d
docker compose ps
```

정상 상태에서는 `api`, `kafka`, `postgres`가 `healthy`이고 `analytics-consumer`가 실행 중입니다. `kafka-init`은 토픽 생성 후 `Exited (0)`이 되는 것이 정상입니다.

### 샘플 이벤트 생성

```bash
python scripts/generate-sample-events.py
```

### 분석 결과 조회

```bash
docker compose exec postgres psql -U gameops -d gameops \
  -c "SELECT * FROM daily_game_metrics ORDER BY metric_date;"

docker compose exec postgres psql -U gameops -d gameops \
  -c "SELECT * FROM retention_metrics ORDER BY cohort_date;"
```

전체 검증 절차와 예상 결과는 [`TESTING.md`](TESTING.md)에 정리했습니다.

Windows PC의 Docker Desktop을 GitHub Actions Self-hosted Runner와 연결해 `main` CI 성공 후 자동 배포하려면 [`SELF_HOSTED_CD.md`](SELF_HOSTED_CD.md)를 따르세요.

## 이벤트 예시

```json
{
  "event_id": "purchase-user-1-d1",
  "event_type": "purchase",
  "user_id": "user-1",
  "game_id": "demo-game",
  "platform": "android",
  "country": "KR",
  "occurred_at": "2026-08-14T12:00:00Z",
  "payload": {
    "amount": 5900,
    "currency": "KRW"
  }
}
```

필수 필드는 `event_id`, `event_type`, `user_id`, `game_id`, `occurred_at`, `payload`입니다. 알 수 없는 필드, 잘못된 timestamp, JSON object가 아닌 payload와 기본 1MiB를 초과한 요청은 거부합니다.

## 주요 지표

| 지표 | 계산 기준 |
|---|---|
| DAU | UTC 날짜별 고유 사용자 수 |
| WAU | UTC 주별 고유 사용자 수 |
| D1 / D7 Retention | 최초 활동일로부터 1일·7일 뒤 재방문한 사용자 비율 |
| 결제 전환율 | DAU 중 `purchase` 또는 `payment_completed` 사용자의 비율 |
| ARPDAU | 날짜별 매출 / DAU |
| ARPPU | 날짜별 매출 / 결제 사용자 수 |
| 평균 세션 시간 | `session_end.payload.duration_seconds`의 평균 |

지표 정의는 [`analytics/schema.sql`](analytics/schema.sql)의 View로 관리합니다. 실제 서비스에서는 타임존, 환율, 환불, 테스트 계정, 이벤트 지연 도착 정책을 별도로 합의해야 합니다.

## 신뢰성과 재처리

이 프로젝트는 end-to-end exactly-once를 주장하지 않고 **at-least-once delivery + 멱등 저장**을 사용합니다.

- Producer는 `acks=all`과 idempotence를 사용합니다.
- 같은 `user_id`를 Kafka key로 사용해 사용자 이벤트의 파티션 순서를 유지합니다.
- Consumer는 DB 저장 후 offset을 commit합니다.
- 실패한 이벤트의 offset은 commit하지 않아 재시작 후 다시 처리합니다.
- PostgreSQL은 `event_id`를 기본키로 사용해 재전송 중복을 제거합니다.
- Kafka와 PostgreSQL 데이터는 Docker named volume에 보존됩니다.

## 로컬 테스트

```bash
# Go 단위 테스트
go test -race ./...

# API → Kafka 통합 Smoke test
./scripts/smoke-test.sh

# Windows PowerShell
.\scripts\smoke-test.ps1
```

테스트 범위:

- 정상 이벤트의 `202 Accepted`
- 필수 필드·timestamp·payload·body 크기 검증
- Kafka 장애 시 `503` 반환
- Kafka 적재 및 Consumer의 PostgreSQL 저장
- 동일 `event_id` 재발행 시 중복 제거
- Consumer 중지 후 Kafka offset 재처리
- 컨테이너 재기동 후 데이터 영속성
- 지표 SQL 결과 확인

## AWS 확장 설계

![GameOps Analytics Pipeline AWS architecture](docs/aws-architecture.png)

로컬의 `API → Kafka → Consumer → 분석 저장소` 흐름을 AWS 운영 환경으로 확장한 목표 아키텍처입니다.

- Route 53과 ALB가 게임 이벤트 요청을 수신합니다.
- Go API는 3개 AZ의 Private App Subnet에 ECS Fargate로 분산 배치합니다.
- Amazon MSK broker는 Private Data Subnet에 분산합니다.
- Consumer Service가 Kafka Consumer Group으로 이벤트를 읽습니다.
- 원본 로그는 S3에 장기 보관하고 Athena로 조회합니다.
- 오류 검색과 운영 대시보드는 OpenSearch로 확장합니다.
- CloudWatch에서 API 오류율, publish latency, consumer lag와 broker 상태를 관찰합니다.

Terraform은 [`terraform/`](terraform/)에 있으며 VPC, 3개 AZ Subnet, NAT Gateway, ALB, ECS Fargate, Auto Scaling, ECR, Amazon MSK, IAM, Security Group과 CloudWatch Log Group을 포함합니다.

> 이 저장소에서는 실제 AWS 리소스를 생성하지 않았습니다. `terraform apply`는 NAT Gateway와 MSK 등 유료 리소스를 만들 수 있으므로 비용 계획과 보안 설정을 검토하기 전에는 실행하지 마십시오.

## 로컬 구성과 AWS 구성의 차이

| 로컬 | AWS 목표 구성 |
|---|---|
| Kafka broker 1개 | 3개 AZ의 Amazon MSK broker |
| PostgreSQL 분석 저장소 | S3 Raw Zone, Athena, OpenSearch 및 필요 시 Redshift |
| 단일 API 컨테이너 | ALB 뒤 ECS Fargate 다중 Task |
| plaintext 내부 통신 | TLS/SASL IAM, KMS 암호화 |
| 수동 SQL 조회 | 대시보드와 운영 경보 연동 |

## 보안과 관측 가능성

- API와 Consumer는 non-root 사용자로 실행합니다.
- Kafka와 PostgreSQL은 Compose 내부 네트워크를 사용합니다.
- 애플리케이션 로그에 payload 전체를 기록하지 않습니다.
- request ID, event ID, Kafka publish latency와 Consumer offset을 기록합니다.
- 요청 크기 제한과 엄격한 JSON schema 검증을 적용합니다.
- 운영 환경에서는 WAF, 게임별 API key 또는 요청 서명, TLS/SASL IAM, Secrets Manager가 추가로 필요합니다.

## 한계와 개선 방향

- 로컬 Kafka는 단일 broker이므로 broker 장애 중에는 API가 요청을 받을 수 없습니다.
- PostgreSQL View는 학습용 규모에 적합하며 대규모 스트림에서는 Flink·Kafka Streams·Spark 등의 집계 계층을 검토해야 합니다.
- 이벤트 스키마 버전과 Schema Registry가 아직 없습니다.
- DLQ, 지연 이벤트 처리, 환불·통화 변환과 데이터 품질 경보가 추가로 필요합니다.
- AWS 다이어그램은 목표 설계이며 Terraform은 정적 검증용입니다.

## 프로젝트 구조

```text
.
├── cmd/server/                 # Go Event API 진입점
├── internal/
│   ├── api/                    # HTTP handler와 단위 테스트
│   ├── config/                 # 환경 변수 검증
│   └── producer/               # Kafka producer adapter
├── analytics/
│   ├── consumer.py             # Kafka → PostgreSQL Consumer
│   ├── schema.sql              # 원본 테이블과 지표 View
│   └── queries.sql             # 분석 예제
├── scripts/
│   ├── generate-sample-events.py
│   ├── smoke-test.ps1
│   └── smoke-test.sh
├── docs/aws-architecture.png
├── terraform/                  # AWS 목표 아키텍처 IaC
├── docker-compose.yml
├── TESTING.md
└── README.md
```

## 프로젝트에서 확인한 문제 해결 관점

- 이벤트 API와 분석 처리를 Kafka로 분리해 처리 속도 차이를 흡수했습니다.
- 저장되지 않은 요청에 성공을 반환하지 않도록 Kafka 확인 후 `202`를 반환했습니다.
- 네트워크 재시도에 따른 중복을 `event_id` 멱등 키로 제어했습니다.
- Consumer 실패 시 offset을 보존해 복구 후 재처리할 수 있도록 했습니다.
- 로컬 단일 broker와 AWS 다중 AZ 설계의 차이를 명확히 문서화했습니다.
