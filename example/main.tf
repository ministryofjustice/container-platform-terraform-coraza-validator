locals {
  cluster_name = terraform.workspace
}

variable "image" {
  description = "Published compatible validator image (tag or digest)."
  type        = string
}

module "coraza_validator" {
  source = "../"

  namespace = "envoy-gateway-system"
  image     = var.image
}
