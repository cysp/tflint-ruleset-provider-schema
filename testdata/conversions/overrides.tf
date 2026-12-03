variable "widened" {
  type    = object({ omitted = optional(bool, false) })
  default = { ommitted = true }
}

variable "replaced" {
  type    = object({ omitted = optional(bool, false) })
  default = { unused_default = true }
}

output "overridden" {
  value = convert({ unused_output = true }, object({}))
}

output "widened" {
  value = var.widened
}

variable "widened_nested" {
  type = object({
    settings = optional(object({ omitted = optional(bool, false) }), { ommitted = true })
  })
  default = {}
}

output "widened_nested" {
  value = var.widened_nested.settings.omitted
}
