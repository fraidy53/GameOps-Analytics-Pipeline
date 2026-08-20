# Windows Self-hosted Runner 로컬 CD 설정

이 가이드는 `main` 브랜치의 CI가 성공하면 GitHub Actions가 이 Windows PC의 Docker Desktop에 GameOps 전체 스택을 자동 배포하도록 설정하는 절차입니다.

## 배포 흐름

```text
main push
  → GitHub-hosted Ubuntu Runner에서 CI
  → CI 성공
  → Windows Self-hosted Runner에서 Local CD
  → docker compose up --build -d
  → Readiness 확인
  → Smoke Test
  → API·Kafka·PostgreSQL·Consumer 상태 확인
```

## 중요 보안 안내

Self-hosted Runner는 워크플로 명령을 네 PC에서 직접 실행합니다. 개인 PC를 연결할 때는 다음 기준을 지키세요.

- 처음에는 저장소를 **Private**으로 운영합니다.
- 공개 저장소의 Pull Request에서 Self-hosted Runner를 사용하지 않습니다.
- CD Workflow는 `main` CI 성공 또는 수동 실행만 허용합니다.
- Runner 등록 토큰과 GitHub Token을 README, 캡처, 커밋에 남기지 않습니다.
- 실습이 끝났다면 Runner를 중지하거나 GitHub 설정에서 제거합니다.

## 1. GitHub 저장소 준비

이 프로젝트 폴더를 GitHub 저장소의 `main` 브랜치에 Push합니다. 다음 두 Workflow가 함께 있어야 합니다.

```text
.github/workflows/ci.yml
.github/workflows/cd-local.yml
```

GitHub의 Actions 화면에서 `CI`가 먼저 정상 실행되는지 확인합니다.

## 2. Runner 등록 화면 열기

GitHub 저장소에서 다음 메뉴로 이동합니다.

```text
Settings → Actions → Runners → New self-hosted runner
```

선택값:

- Runner image: Windows
- Architecture: x64

화면에 다운로드, 압축 해제와 등록 명령이 표시됩니다. 명령에 들어 있는 등록 Token은 보통 한 시간 동안만 유효하므로 문서에 복사해 보관하지 마세요.

## 3. Windows Runner 설치

PowerShell을 열고 전용 폴더를 만듭니다.

```powershell
New-Item -ItemType Directory -Force C:\actions-runner
Set-Location C:\actions-runner
```

그다음 GitHub 화면에 표시된 **Download**와 **Configure** 명령을 순서대로 실행합니다. 버전과 Token이 계속 변경되므로 이 문서에 고정된 다운로드 URL이나 Token을 적지 않습니다.

설정 질문에는 다음처럼 답합니다.

```text
Runner group: Default
Runner name: bomin-gameops-runner
Additional labels: gameops
Work folder: _work
Run as service: N
```

`gameops` Label이 꼭 필요합니다. CD Workflow가 다음 Label을 모두 만족하는 Runner를 기다리도록 설정되어 있습니다.

```yaml
runs-on: [self-hosted, Windows, X64, gameops]
```

## 4. Docker Desktop과 Runner 실행

Docker Desktop을 먼저 실행하고 Engine이 준비될 때까지 기다립니다. 같은 Windows 사용자 PowerShell에서 확인합니다.

```powershell
docker version
docker compose version
```

두 명령이 정상이라면 Runner 폴더에서 실행합니다.

```powershell
Set-Location C:\actions-runner
.\run.cmd
```

정상 상태:

```text
Connected to GitHub
Listening for Jobs
```

처음에는 Runner를 Windows Service로 설치하지 않는 것을 권장합니다. Docker Desktop은 로그인한 사용자 세션에서 실행되기 때문에 다른 서비스 계정이 Docker named pipe에 접근하지 못할 수 있습니다.

## 5. GitHub에서 Runner 상태 확인

다시 다음 화면으로 이동합니다.

```text
Settings → Actions → Runners
```

Runner 상태가 `Idle`이고 Label에 다음 값이 보여야 합니다.

```text
self-hosted
Windows
X64
gameops
```

`Offline`이면 `run.cmd` 창이 실행 중인지 확인합니다.

## 6. 첫 수동 CD 실행

자동 배포 전에 수동 실행으로 먼저 검증합니다.

```text
GitHub → Actions → Local CD → Run workflow → main
```

성공하면 네 PC에서 다음 서비스가 실행됩니다.

```powershell
docker compose -p gameops-analytics-pipeline ps -a
```

또는 Docker Desktop에서 다음 컨테이너를 확인합니다.

- API
- Kafka
- Kafka Init: `Exited (0)`이 정상
- PostgreSQL
- Analytics Consumer

API 확인:

```powershell
Invoke-RestMethod http://localhost:8080/health/ready
```

## 7. 자동 CD 검증

작은 문서 변경을 Commit해 `main`에 Push합니다.

```powershell
git add .
git commit -m "docs: verify local cd"
git push origin main
```

예상 순서:

1. `CI` Workflow 실행
2. CI 성공
3. `Local CD` Workflow 실행
4. Self-hosted Runner가 Job 수신
5. Compose 재배포
6. Readiness 성공
7. Smoke Test 성공

CI가 실패하면 Local CD의 배포 Job은 실행되지 않습니다.

## 8. 배포 데이터 보존

Compose에 고정된 프로젝트 이름과 Named Volume을 사용하므로 재배포해도 Kafka와 PostgreSQL 데이터는 유지됩니다.

```yaml
name: gameops-analytics-pipeline
```

Workflow는 다음 명령을 사용하며 Volume을 삭제하지 않습니다.

```powershell
docker compose up --build -d --remove-orphans
```

`docker compose down -v`는 CD Workflow에서 사용하지 않습니다.

## 9. 자주 발생하는 문제

### Job이 계속 Queued일 때

- `run.cmd`가 실행 중인지 확인합니다.
- GitHub Runner 상태가 `Idle`인지 확인합니다.
- Runner에 `gameops` Label이 있는지 확인합니다.
- 저장소 Actions 사용이 허용되어 있는지 확인합니다.

### Docker 접근 권한 오류

Runner를 서비스가 아니라 Docker Desktop과 같은 사용자 세션에서 `run.cmd`로 실행합니다.

```powershell
docker version
```

이 명령이 Runner를 실행한 동일한 PowerShell에서 성공해야 합니다.

### 8080 또는 5432 포트 충돌

```powershell
Get-NetTCPConnection -LocalPort 8080,5432 -ErrorAction SilentlyContinue
```

기존 GameOps Compose가 아닌 다른 프로그램이 사용 중이면 해당 프로그램을 종료하거나 `.env`의 포트를 변경합니다.

### Readiness 실패

```powershell
docker compose -p gameops-analytics-pipeline ps -a
docker compose -p gameops-analytics-pipeline logs --tail 150
```

`kafka-init` 로그에 다음 오류가 있으면 Windows Checkout이 셸 스크립트를 CRLF로 변경한 상태입니다.

```text
/scripts/create-topics.sh: line 2: set: pipefail
: invalid option name
```

저장소의 `.gitattributes`는 `*.sh`를 LF로 고정합니다. 또한 `kafka-init`은 실행 직전에 숨은 CR 문자를 제거하므로, Windows Runner의 기존 작업 폴더에 CRLF 파일이 남아 있어도 정상 실행됩니다. 처음 적용할 때 저장소 파일도 다시 정규화해 Commit합니다.

```powershell
git add --renormalize .
git status
git commit -m "fix: preserve LF for container shell scripts"
git push origin main
```

다음 CD 실행에서는 `kafka-init`이 `Exited (0)`으로 완료되어야 합니다.

### Docker Hub TLS handshake timeout

다음 오류는 Dockerfile 문제보다 Docker Hub 통신이 일시적으로 지연된 경우가 많습니다.

```text
net/http: TLS handshake timeout
```

Local CD는 이미지 빌드를 최대 3번 재시도하고, 모두 실패하면 Readiness로 넘어가지 않고 즉시 실패하도록 구성되어 있습니다. Docker Desktop의 인터넷 연결과 Docker Hub 상태를 확인한 뒤 Workflow를 다시 실행합니다.

### Consumer가 Snappy 오류로 재시작할 때

```powershell
docker compose -p gameops-analytics-pipeline build --no-cache analytics-consumer
docker compose -p gameops-analytics-pipeline up -d analytics-consumer
```

## 10. Runner 중지와 제거

일시 중지는 `run.cmd` 창에서 `Ctrl+C`를 누릅니다.

완전히 제거하려면 먼저 GitHub에서 Runner 제거 화면을 열어 표시되는 제거 Token과 명령을 사용합니다.

```text
Settings → Actions → Runners → 해당 Runner → Remove
```

등록 Token과 마찬가지로 제거 Token도 문서나 Git에 저장하지 않습니다.
