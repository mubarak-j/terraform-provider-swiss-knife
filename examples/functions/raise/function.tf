variable "region" {
  type    = string
  default = "us-east-1"
}

locals {
  # Fails with "var.region must not be empty" when the variable is set to "".
  region = var.region != "" ? var.region : provider::swiss-knife::raise("var.region must not be empty")
}
