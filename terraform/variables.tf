variable "aws_region" {
  description = "AWS region for the example architecture."
  type        = string
  default     = "ap-northeast-2"
}

variable "project_name" {
  description = "Prefix used for resource names."
  type        = string
  default     = "gameops-analytics"
}

variable "vpc_cidr" {
  description = "CIDR block for the VPC."
  type        = string
  default     = "10.20.0.0/16"
}

variable "container_image" {
  description = "Immutable API container image URI, preferably pinned by digest."
  type        = string
}

variable "api_desired_count" {
  description = "Number of API tasks spread across private app subnets."
  type        = number
  default     = 2
}

variable "kafka_instance_type" {
  description = "MSK broker instance type for the design example."
  type        = string
  default     = "kafka.m5.large"
}
