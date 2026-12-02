terraform {
  required_version = ">= 1.10"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.0"
    }
  }

  # Partial configuration: the bucket and region are passed by `make tf-init`
  # (-backend-config) so no account ID is stored in the repo.
  backend "s3" {
    key          = "cx-case-pipeline/prod.tfstate"
    use_lockfile = true
    encrypt      = true
  }
}
