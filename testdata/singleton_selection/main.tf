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

variable "name" {
  type     = string
  nullable = false
}

locals { named = { (var.name) = { disbaled = true, note = var.name } } }

output "sole" {
  type  = object({ disabled = optional(bool, false), note = string })
  value = one(values(local.named))
}

output "zeroth" {
  type  = object({ disabled = optional(bool, false), note = string })
  value = values(local.named)[0]
}

output "outside" {
  value = try(convert(values(local.named)[1], object({ disabled = optional(bool, false) })).disabled, "caught")
}

output "incompatible" {
  value = can(convert(one(values(local.named)), object({ note = list(string) })))
}

output "sole_with_private_value" {
  sensitive = true
  type      = object({ disabled = optional(bool, false), note = string })
  value     = one(values({ (var.name) = { disbaled = true, note = var.private_key } }))
}

output "maybe_one" {
  value = try(convert(one(values({ (var.maybe) = local.row })), object({ disabled = optional(bool, false) })).disabled, "caught")
}

locals {
  payload = { disbaled = true, note = var.name }
}

output "maybe_index" {
  value = try(convert(values({ (var.maybe) = local.payload })[0], object({ disabled = optional(bool, false), note = string })).disabled, "caught")
}

output "nonnull_index" {
  value = can(convert(values({ (var.name) = local.payload })[0], object({ disabled = optional(bool, false), note = string })))
}

output "nonnull_one" {
  value = can(convert(one(values({ (var.name) = local.payload })), object({ disabled = optional(bool, false), note = string })))
}

output "sole_tuple" {
  type  = tuple([object({ disabled = optional(bool, false), note = string })])
  value = values(local.named)
}

output "nullable_tuple" {
  value = try(convert(values({ (var.maybe) = local.payload }), tuple([object({ disabled = optional(bool, false), note = string })]))[0].disabled, "caught")
}

output "positional_tuple" {
  value = convert(concat(values(local.named), [7]), tuple([object({ disabled = optional(bool, false), note = string }), number]))[0].disabled
}

output "wrong_position" {
  value = can(convert(concat(values(local.named), [7]), tuple([number, object({ disabled = optional(bool, false), note = string })])))
}

output "wrong_length" {
  value = can(convert(values(local.named), tuple([object({ disabled = optional(bool, false), note = string }), number])))
}
