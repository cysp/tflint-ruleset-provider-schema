variable "private_text" {
  type      = string
  sensitive = true
}

variable "declared" { type = string }

locals {
  entries = {}

  selected = try(local.entries.missing, { extra = sensitive(true), declared = var.declared })
  choices = try(local.entries.missing,
    { extra = tobool(var.private_text), declared = "123" },
    { extra = true, declared = "invalid" },
  )
}

output "unreachable_tail" {
  type  = object({ flag = bool })
  value = try(local.entries.missing, { extra = true, flag = true }, sensitive({ unrelated = true }))
}

output "selected" {
  sensitive = true
  value     = try(convert(local.selected, object({ declared = number })).declared, 0)
}

output "one_invalid_choice" {
  sensitive = true
  value     = try(convert(local.choices, object({ declared = number })).declared, 0)
}

output "common_key" {
  sensitive = true
  type      = object({ flag = optional(bool, false) })
  value     = try(local.entries.missing, { extra = tobool(var.private_text) }, { extra = true })
}

output "fallible_last" {
  sensitive = true
  value = try(convert(try(local.entries.missing,
    { extra = true, declared = tobool(var.private_text) },
  ), object({ declared = bool })).declared, false)
}

output "declared_input" {
  type  = object({ flag = optional(bool, false) })
  value = try(local.entries.missing, { extra = var.private_text })
}

locals {
  private_object = sensitive(var.private_text == "true" ? { status = true } : { other = true })
}

output "private_member" {
  sensitive = true
  type      = object({ flag = bool })
  value     = try({ extra = true, flag = local.private_object.status }, { flag = false })
}

output "private_conversion" {
  sensitive = true
  value = try(convert(try(local.entries.missing,
    { extra = true, declared = var.private_text },
  ), object({ declared = bool })).declared, false)
}

output "private_string" {
  sensitive = true
  type      = object({ declared = string })
  value     = try(local.entries.missing, { extra = true, declared = var.private_text })
}

variable "status" {
  type    = bool
  default = true
}

output "shadowed_input" {
  sensitive = true
  type      = list(object({ flag = bool }))
  value     = [for var in [local.private_object] : try({ extra = true, flag = var.status }, { flag = false })]
}

locals {
  options          = { yes = { extra = true, flag = true }, other = sensitive({}) }
  selected_options = { true = local.options, invalid = {} }[var.private_text]
}

output "public_member" {
  type  = object({ flag = bool })
  value = try(merge(local.options, {})[lower("YES")], { flag = false })
}

output "private_index" {
  sensitive = true
  type      = object({ flag = bool })
  value     = try(local.options[var.private_text == "true" ? "yes" : "missing"], { flag = false })
}

output "private_membership" {
  sensitive = true
  type      = object({ flag = bool })
  value     = try(local.selected_options[lower("YES")], { flag = false })
}

output "fallible_sibling" {
  sensitive = true
  type      = object({ flag = bool })
  value     = try(merge(local.options, { other = tobool(var.private_text) })[lower("YES")], { flag = false })
}
