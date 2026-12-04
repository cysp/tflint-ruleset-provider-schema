variable "key" { type = string }

locals {
  row   = { disbaled = true }
  table = { (var.key) = local.row }
}

output "selected" {
  type  = object({ disabled = optional(bool, false) })
  value = local.table[var.key]
}

output "inline" {
  type  = object({ disabled = optional(bool, false) })
  value = { (var.key) = local.row }[var.key]
}

output "lookup" {
  type  = object({ disabled = optional(bool, false) })
  value = lookup(local.table, var.key, {})
}

output "zipped" {
  type  = object({ disabled = optional(bool, false) })
  value = zipmap([var.key], [local.row])[var.key]
}

variable "private_key" {
  type      = string
  sensitive = true
  default   = "private"
}

variable "maybe" { type = string }

output "caught" {
  value = try(convert({ (var.maybe) = local.row }[var.maybe], object({ disabled = optional(bool, false) })).disabled, "caught")
}

output "default_failed" {
  value = try(convert(lookup(local.table, var.key, tonumber("bad")), object({ disabled = optional(bool, false) })).disabled, "caught")
}

output "different" {
  value = try(convert(local.table["other"], object({ disabled = optional(bool, false) })).disabled, "caught")
}

output "shadowed" {
  value = [for var in [{ key = "other" }] : try(convert(local.table[var.key], object({ disabled = optional(bool, false) })).disabled, "caught")]
}

output "private" {
  sensitive = true
  type      = object({ disabled = optional(bool, false) })
  value     = { (var.private_key) = local.row }[var.private_key]
}

locals {
  normalized = lower(var.key)
  zipped     = zipmap([local.normalized], [local.row])
}

output "normalized" {
  type  = object({ disabled = optional(bool, false) })
  value = { (lower(var.key)) = local.row }[lower(var.key)]
}

output "aliased" {
  type  = object({ disabled = optional(bool, false) })
  value = lookup(local.zipped, local.normalized, {})
}

variable "number" {
  type     = number
  nullable = false
}

output "numeric" {
  value = can(convert({ (var.number) = local.row }[var.number], object({ disabled = optional(bool, false) })))
}

output "invalid_row" {
  value = try(convert({ (var.number) = merge(local.row, { disabled = [] }) }[var.number], object({ disabled = bool })).disabled, "caught")
}
