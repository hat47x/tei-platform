# legacy on-premise Terraform, used as an import sample
provider "aws" {
  region = "ap-northeast-1"
}

module "legacy_network" {
  source = "./modules/network"
}

resource "aws_s3_bucket" "legacy_bucket" {
  bucket = "legacy-order-assets"
}

resource "aws_db_instance" "legacy_db" {
  engine = "postgres"
}

resource "aws_lambda_function" "legacy_job" {
  function_name = "legacy-order-job"
}
