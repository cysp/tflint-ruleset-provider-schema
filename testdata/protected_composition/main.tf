variable "pick" {
  type      = bool
  sensitive = true
  nullable  = false
}

locals {
  required = [{ disabled = false }, { disbaled = true }]
  optional = var.pick ? [{ disabled = false }] : []
  rows     = concat(local.optional, local.required)
  groups   = { gallery = local.rows, other = [] }
}

output "member" {
  type      = set(object({ disabled = optional(bool, false) }))
  sensitive = true
  value     = local.groups.gallery
}

output "nested" {
  type      = set(object({ disabled = optional(bool, false) }))
  sensitive = true
  value     = concat(local.rows, local.rows)
}

output "first_success" {
  type      = set(object({ disabled = optional(bool, false) }))
  sensitive = true
  value     = try(local.rows, [])
}

output "selected_member" {
  type      = set(object({ disabled = optional(bool, false) }))
  sensitive = true
  value     = local.groups[var.pick ? "gallery" : "other"]
}

output "caught_error" {
  type      = set(object({ disabled = optional(bool, false) }))
  sensitive = true
  value     = try({ gallery = local.rows, other = [true][var.pick ? 0 : 1] }.gallery, [])
}

variable "index" { type = number }

locals {
  tuple = [local.rows, []]
}

output "tuple_index" {
  type      = set(object({ disabled = optional(bool, false) }))
  sensitive = true
  value     = local.tuple[0]
}

output "computed_index" {
  type      = set(object({ disabled = optional(bool, false) }))
  sensitive = true
  value     = local.tuple[substr("000", 1, 2)]
}

output "protected_index" {
  type      = set(object({ disabled = optional(bool, false) }))
  sensitive = true
  value     = local.tuple[var.pick ? 0 : 1]
}

output "unknown_index" {
  type      = set(object({ disabled = optional(bool, false) }))
  sensitive = true
  value     = local.tuple[var.index]
}

output "missing_index" {
  type      = set(object({ disabled = optional(bool, false) }))
  sensitive = true
  value     = try(local.tuple[7], [])
}

output "tuple_sibling_error" {
  type      = set(object({ disabled = optional(bool, false) }))
  sensitive = true
  value     = try([local.rows, [true][var.pick ? 0 : 1]][0], [])
}
