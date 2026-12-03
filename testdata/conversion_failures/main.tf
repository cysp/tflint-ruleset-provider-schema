variable "items" { type = list(bool) }

variable "index" {
  type      = number
  sensitive = true
  default   = 0
}

locals {
  items = var.items
}

output "source" {
  value = try(convert({ extra = true, declared = local.items[0] }, object({ declared = bool })), "caught")
}

output "fallback" {
  value = try(local.items[0], convert({ ommitted = true }, object({ omitted = optional(bool, false) })).omitted)
}

output "iterations" {
  value = [for row in [[], [true]] : try(row[0], convert({ ommitted = true }, object({ omitted = optional(bool, false) })).omitted)]
}

output "private" {
  sensitive = true
  value     = try([true][var.index], convert({ private_fallback = true }, object({ flag = optional(bool, false) })).flag)
}

output "deferred" {
  value = try({ none = true }[uuid()], convert({ deferred_fallback = true }, object({ flag = optional(bool, false) })).flag)
}

output "mixed" {
  value = try(convert({ extra = uuid(), declared = local.items[0] }, object({ declared = bool })).declared, false)
}

output "invalid_key" {
  value = try(convert({ extra = true, (null) = true }, object({})), "caught")
}

output "iterator_function" {
  value = [for text in ["[true]"] : try(jsondecode(text)[0], convert({ unused = true }, object({ flag = optional(bool, false) })).flag)]
}

output "failed_function" {
  value = try(convert({ extra = true, declared = tonumber("invalid") }, object({ declared = number })), "caught")
}

output "deferred_sibling_of_failed_function" {
  value = try(convert({ extra = uuid(), declared = tonumber("invalid") }, object({ declared = number })), "caught")
}

output "deferred_operand_of_failed_function" {
  value = try(convert({ extra = true, declared = tonumber("invalid") + length(uuid()) }, object({ declared = number })), "caught")
}

resource "terraform_data" "pending" {}

output "host_unknown" {
  value = convert({ extra = uuid(), declared = length(terraform_data.pending.id) }, object({ declared = number })).declared
}

output "incompatible_deferred" {
  value = try(convert({ extra = true, declared = uuid() }, object({ declared = list(string) })), "caught")
}

output "compatible_deferred" {
  value = convert({ extra = true, declared = uuid() }, object({ declared = string })).declared
}
