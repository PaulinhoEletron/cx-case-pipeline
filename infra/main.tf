provider "aws" {
  region = var.region

  default_tags {
    tags = {
      project    = var.project
      managed_by = "terraform"
    }
  }
}

data "aws_caller_identity" "current" {}

locals {
  # The secret itself is created outside Terraform (make webhook-secret) so its
  # value never lands in state. Only its name and ARN are used here.
  webhook_secret_param = "/${var.project}/webhook-secret"
  webhook_secret_arn   = "arn:aws:ssm:${var.region}:${data.aws_caller_identity.current.account_id}:parameter${local.webhook_secret_param}"
  # Shared secret Cloudflare sends as X-Origin-Auth (make origin-secret).
  origin_auth_param = "/${var.project}/origin-auth"
  origin_auth_arn   = "arn:aws:ssm:${var.region}:${data.aws_caller_identity.current.account_id}:parameter${local.origin_auth_param}"
}

module "table" {
  source = "./modules/table"
  name   = "${var.project}-cases"
}

module "queue" {
  source = "./modules/queue"
  name   = "${var.project}-cases"
}

module "api" {
  source               = "./modules/api"
  function_name        = "${var.project}-api"
  zip_path             = "${path.root}/../dist/api.zip"
  table_name           = module.table.name
  table_arn            = module.table.arn
  queue_name           = module.queue.name
  queue_arn            = module.queue.arn
  webhook_secret_param = local.webhook_secret_param
  webhook_secret_arn   = local.webhook_secret_arn
  origin_auth_param    = local.origin_auth_param
  origin_auth_arn      = local.origin_auth_arn
  reserved_concurrency = var.reserved_concurrency
}

module "worker" {
  source               = "./modules/worker"
  function_name        = "${var.project}-worker"
  zip_path             = "${path.root}/../dist/worker.zip"
  table_name           = module.table.name
  table_arn            = module.table.arn
  queue_name           = module.queue.name
  queue_arn            = module.queue.arn
  reserved_concurrency = var.reserved_concurrency
  region               = var.region
  bedrock_model_id     = var.bedrock_model_id
}

module "budget" {
  source                = "./modules/budget"
  project               = var.project
  alert_email           = var.alert_email
  create_account_budget = var.create_account_budget
}

# Certificate for the custom domain. DNS is in Cloudflare, so validation is
# manual: the owner adds the CNAME from `make outputs`. There is deliberately
# no aws_acm_certificate_validation, so a deploy never waits on DNS.
resource "aws_acm_certificate" "domain" {
  domain_name       = var.domain_name
  validation_method = "DNS"

  lifecycle {
    create_before_destroy = true
  }
}

resource "aws_apigatewayv2_domain_name" "domain" {
  domain_name = var.domain_name

  domain_name_configuration {
    certificate_arn = aws_acm_certificate.domain.arn
    endpoint_type   = "REGIONAL"
    security_policy = "TLS_1_2"
  }
}

resource "aws_apigatewayv2_api_mapping" "domain" {
  api_id      = module.api.api_id
  domain_name = aws_apigatewayv2_domain_name.domain.id
  stage       = module.api.stage_id
}
