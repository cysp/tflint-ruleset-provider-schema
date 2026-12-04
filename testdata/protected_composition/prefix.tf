locals {
  mandatory = [local.required[1]]
  ordered   = concat(local.mandatory, local.optional)
  filtered = [for row in [
    { keep = true, field = local.required[1] },
    { keep = var.pick, field = local.required[0] },
  ] : row.field if row.keep]
}

output "prefix" {
  sensitive = true
  type      = object({ disabled = optional(bool, false) })
  value     = concat(local.mandatory, local.optional)[0]
}

output "prefix_alias" {
  sensitive = true
  value     = convert(local.ordered[0], object({ disabled = optional(bool, false) }))
}

output "filtered_prefix" {
  sensitive = true
  type      = object({ disabled = optional(bool, false) })
  value     = local.filtered[0]
}

output "shifted" {
  sensitive = true
  type      = object({ disabled = optional(bool, false) })
  value     = concat(local.optional, local.mandatory)[0]
}

output "tail_succeeds" {
  sensitive = true
  value = can(convert(concat(local.mandatory, [{ disabled = [true][var.pick ? 1 : 0] }])[0],
  object({ disabled = optional(bool, false) })))
}

output "nested_prefix" {
  sensitive = true
  type      = object({ disabled = optional(bool, false) })
  value     = concat([{}], local.ordered)[1]
}

output "unconverted_tail" {
  sensitive = true
  value = convert(concat(local.mandatory, var.pick ? [{ disabled = "invalid" }] : [])[0],
  object({ disabled = optional(bool, false) }))
}

output "filtered_shifted" {
  sensitive = true
  type      = object({ disabled = optional(bool, false) })
  value = [for row in [
    { keep = var.pick, field = local.required[0] },
    { keep = true, field = local.required[1] },
  ] : row.field if row.keep][0]
}
