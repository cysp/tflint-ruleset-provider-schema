variable "widened" {
  type = map(bool)
}

variable "replaced" {
  default = {}
}

output "overridden" {
  value = var.replaced.omitted
}

variable "widened_nested" {
  type = any
}
