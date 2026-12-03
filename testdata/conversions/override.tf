variable "widened" {
  type = map(bool)
}

variable "replaced" {
  default = {}
}

output "overridden" {
  value = var.replaced.omitted
}

module "primary_count" {
  for_each = {}
}

module "overridden_count" {
  count   = 1
  options = { ommitted = count.index == 0 }
}

variable "widened_nested" {
  type = any
}
