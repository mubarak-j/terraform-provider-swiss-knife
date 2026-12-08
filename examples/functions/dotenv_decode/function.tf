# Uses the same env file as Docker Compose for the Lambda environment.
locals {
  # For an app.env that holds "LOG_LEVEL=debug": { LOG_LEVEL = "debug" }
  app_env = provider::swiss-knife::dotenv_decode(file("${path.module}/app.env"))
}

resource "aws_lambda_function" "app" {
  function_name = "app"
  role          = aws_iam_role.app.arn
  image_uri     = var.image_uri
  package_type  = "Image"

  environment {
    variables = local.app_env
  }
}

output "log_level" {
  # "debug"
  value = local.app_env["LOG_LEVEL"]
}
