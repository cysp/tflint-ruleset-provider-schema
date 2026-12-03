variable "options" {
  type = object({ omitted = optional(bool, false) })
}

output "omitted" {
  value = var.options.omitted
}
