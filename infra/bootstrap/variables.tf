variable "region" {
  type    = string
  default = "us-east-1"
}

variable "project" {
  type    = string
  default = "cx-case-pipeline"
}

variable "github_repo" {
  type    = string
  default = "PaulinhoEletron/cx-case-pipeline"
}

variable "create_oidc_provider" {
  type        = bool
  description = "True when the account has no GitHub OIDC provider yet (decided by make bootstrap-plan)."
  default     = false
}
