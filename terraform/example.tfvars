aws_region        = "ap-northeast-2"
project_name      = "gameops-analytics"
api_desired_count = 2

# Replace with the API image built and pushed to ECR before terraform apply.
container_image = "123456789012.dkr.ecr.ap-northeast-2.amazonaws.com/gameops-analytics-api:replace-me"
