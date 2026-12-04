variable "choice" { type = bool }
variable "text" {
  type     = string
  nullable = false
}

locals {
  bad  = { id = "m", disbaled = true }
  good = { id = "z", disabled = true }
}

output "null_comparison" {
  value = try(convert([local.bad][(var.choice ? null : null) == null ? 0 : 0], object({ id = string, disabled = optional(bool, false) })), local.good)
}

output "number_comparison" {
  value = try(convert([local.bad][(var.choice ? 0 : 0) == 0 ? 0 : 0], object({ id = string, disabled = optional(bool, false) })), local.good)
}

output "and_conversion" {
  value = try(convert([local.bad][false && var.text ? 0 : 0], object({ id = string, disabled = optional(bool, false) })), local.good)
}

output "or_conversion" {
  value = try(convert([local.bad][true || var.text ? 0 : 0], object({ id = string, disabled = optional(bool, false) })), local.good)
}

output "short_circuit" {
  value = try(convert([local.bad][false && (var.choice ? true : false) ? 0 : 0], object({ id = string, disabled = optional(bool, false) })), local.good)
}

output "partial_number_index" {
  value = can(convert([merge(local.bad, { tag = var.choice })][var.choice ? 0 : 0], object({ id = string, disabled = optional(bool, false), tag = bool })))
}

output "partial_length_index" {
  value = can(convert([merge(local.bad, { tag = var.choice })][length(var.choice ? ["a"] : ["b"]) - 1], object({ id = string, disabled = optional(bool, false), tag = bool })))
}

output "fallible_index" {
  type  = object({ id = string, disabled = optional(bool, false) })
  value = try([local.bad][var.choice ? 0 : 0], local.good)
}

output "fallible_length" {
  type  = object({ id = string, disabled = optional(bool, false) })
  value = try([local.bad][length(var.choice ? ["a"] : ["b"]) - 1], local.good)
}
