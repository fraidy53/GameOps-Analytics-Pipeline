output "alb_url" {
  description = "HTTP demo endpoint. Add ACM and an HTTPS listener before production use."
  value       = "http://${aws_lb.api.dns_name}"
}

output "ecr_repository_url" {
  value = aws_ecr_repository.api.repository_url
}

output "msk_bootstrap_brokers" {
  value     = aws_msk_cluster.this.bootstrap_brokers
  sensitive = true
}

output "vpc_id" {
  value = aws_vpc.this.id
}

