output "conditional_call_succeeds" {
  value = can(convert(var.nullable_pick ? [{ disbaled = true }] : [{ disbaled = false }], list(object({ disabled = optional(bool, false) }))))
}

output "conditional_member" {
  sensitive = true
  type      = list(object({ disabled = optional(bool, false) }))
  value     = var.output_pick ? [{ disbaled = true }] : [{ disbaled = true }]
}

output "nonnull_call" {
  sensitive = true
  value     = convert(var.pick ? [{ disbaled = true }] : [{ disbaled = true }], list(object({ disabled = optional(bool, false) })))
}

variable "output_pick" {
  type      = bool
  sensitive = true
  default   = false
}
