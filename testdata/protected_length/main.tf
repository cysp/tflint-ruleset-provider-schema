variable "pick" {
  type      = bool
  sensitive = true
  nullable  = false
}

locals {
  required = [{ disabled = false }, { disbaled = true }]
  optional = var.pick ? [{ disabled = false }] : []
  rows     = concat(local.optional, local.required)
}

output "flags" {
  sensitive = true
  type      = set(object({ disabled = optional(bool, false) }))
  value     = local.rows
}

output "append" {
  sensitive = true
  value     = convert(concat(local.required, local.optional), list(object({ disabled = optional(bool, false) })))
}

output "filtered" {
  sensitive = true
  type      = set(object({ disabled = optional(bool, false) }))
  value = [for row in [
    { keep = var.pick, field = { disabled = false } },
    { keep = true, field = { disbaled = true } },
  ] : row.field if row.keep]
}

output "conditional_only" {
  sensitive = true
  type      = set(object({ disabled = optional(bool, false) }))
  value     = concat([{ disabled = false }], var.pick ? [{ disbaled = true }] : [])
}

output "conversion_succeeds" {
  sensitive = true
  value = can(convert(concat(local.required, var.pick ? [{ disabled = "invalid" }] : []),
  set(object({ disabled = optional(bool, false) }))))
}

output "first" {
  sensitive = true
  type      = object({ disabled = optional(bool, false) })
  value     = concat(local.optional, [{ disbaled = true }])[0]
}

variable "public_pick" { type = bool }

output "original" {
  sensitive = true
  type      = set(object({ disabled = optional(bool, false) }))
  value     = concat(local.required, sensitive(var.public_pick) ? [{ disabled = false }] : [])
}

variable "nullable_pick" {
  type      = bool
  sensitive = true
  default   = null
}

output "nullable_call_succeeds" {
  sensitive = true
  value = can(convert(concat(local.required, var.nullable_pick ? [{ disabled = false }] : []),
  set(object({ disabled = optional(bool, false) }))))
}

variable "public_nonnull" {
  type     = bool
  nullable = false
}

output "wrapped" {
  sensitive = true
  value     = convert(concat(local.required, sensitive(var.public_nonnull) ? [{ disabled = false }] : []), set(object({ disabled = optional(bool, false) })))
}

locals {
  unchecked = concat(local.required, var.pick ? [{ disabled = "invalid" }] : [])
}

output "aliased_conversion_succeeds" {
  sensitive = true
  value     = can(convert(local.unchecked, set(object({ disabled = optional(bool, false) }))))
}
