resource "aws_security_group" "alb" {
  name        = "${var.project_name}-alb"
  description = "Internet ingress to the public ALB"
  vpc_id      = aws_vpc.this.id
}

resource "aws_security_group" "api" {
  name        = "${var.project_name}-api"
  description = "Traffic to API tasks only from the ALB"
  vpc_id      = aws_vpc.this.id
}

resource "aws_security_group" "msk" {
  name        = "${var.project_name}-msk"
  description = "Kafka broker access only from API tasks"
  vpc_id      = aws_vpc.this.id
}

resource "aws_vpc_security_group_ingress_rule" "alb_http" {
  security_group_id = aws_security_group.alb.id
  description       = "HTTP demo listener; use HTTPS in production"
  ip_protocol       = "tcp"
  from_port         = 80
  to_port           = 80
  cidr_ipv4         = "0.0.0.0/0"
}

resource "aws_vpc_security_group_egress_rule" "alb_to_api" {
  security_group_id            = aws_security_group.alb.id
  description                  = "ALB to API tasks"
  ip_protocol                  = "tcp"
  from_port                    = 8080
  to_port                      = 8080
  referenced_security_group_id = aws_security_group.api.id
}

resource "aws_vpc_security_group_ingress_rule" "api_from_alb" {
  security_group_id            = aws_security_group.api.id
  description                  = "API traffic only from ALB"
  ip_protocol                  = "tcp"
  from_port                    = 8080
  to_port                      = 8080
  referenced_security_group_id = aws_security_group.alb.id
}

resource "aws_vpc_security_group_egress_rule" "api_all" {
  security_group_id = aws_security_group.api.id
  description       = "Kafka, ECR and AWS service access"
  ip_protocol       = "-1"
  cidr_ipv4         = "0.0.0.0/0"
}

resource "aws_vpc_security_group_ingress_rule" "msk_from_api" {
  security_group_id            = aws_security_group.msk.id
  description                  = "Kafka listeners only from API tasks"
  ip_protocol                  = "tcp"
  from_port                    = 9092
  to_port                      = 9094
  referenced_security_group_id = aws_security_group.api.id
}

resource "aws_vpc_security_group_egress_rule" "msk_all" {
  security_group_id = aws_security_group.msk.id
  description       = "MSK control plane and cluster communication"
  ip_protocol       = "-1"
  cidr_ipv4         = "0.0.0.0/0"
}

