# AWS Terraform 설계 코드

이 디렉터리는 개인 프로젝트의 AWS 확장 설계 코드이며 실제 리소스를 생성하지 않았다. 3개 AZ에 Public/App/Data subnet을 나누고 ALB, ECS Fargate, Amazon MSK를 배치한다.

## 정적 검증

```bash
terraform fmt -recursive
terraform init -backend=false
terraform validate
terraform plan -var-file=example.tfvars
```

`apply`하면 NAT Gateway 2개, ALB, ECS 및 MSK 브로커 등 비용이 발생한다. 실습 계정에서 무심코 실행하지 않는다.

현재 코드는 로컬 애플리케이션과 호환되도록 MSK의 VPC 내부 plaintext bootstrap broker를 사용한다. 운영 전환 시에는 API producer에 TLS/SASL IAM 인증을 추가하고 MSK의 plaintext listener를 비활성화해야 한다. ALB도 ACM 인증서를 연결한 HTTPS listener로 교체하고 HTTP는 HTTPS로 redirect해야 한다.
