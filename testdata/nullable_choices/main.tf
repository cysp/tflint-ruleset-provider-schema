variable "guard" { type = bool }

output "caught_match" {
  type  = object({ id = string, disabled = optional(bool, false) })
  value = try(one([for f in concat(var.guard ? [local.good] : [], [local.bad]) : f if f.id == "b"]), local.good)
}

output "caught_conversion" {
  value = try(convert(one([for f in concat(var.guard ? [local.good] : [], [local.bad]) : f if f.id == "b"]), object({ id = string, disabled = optional(bool, false) })), local.good)
}

output "can_lookup" {
  value = can(convert(lookup({ b = local.bad }, var.guard ? "b" : "missing", local.bad), object({ id = string, disabled = optional(bool, false) })))
}

output "can_coalesce" {
  value = can(convert(coalescelist(var.guard ? [local.bad] : [], [local.bad]), list(object({ id = string, disabled = optional(bool, false) }))))
}

output "can_shared" {
  value = can(convert(try({ b = local.bad }[var.guard ? "b" : "missing"], local.bad), object({ id = string, disabled = optional(bool, false) })))
}

output "single_choice" {
  type  = object({ id = string, disabled = optional(bool, false) })
  value = try(one(coalescelist(var.guard ? [local.bad] : [], [local.bad])), local.bad)
}

output "ambiguous_length" {
  type  = object({ id = string, disabled = optional(bool, false) })
  value = try(one(coalescelist(var.guard ? [local.bad, local.bad] : [], [local.bad])), local.good)
}

locals {
  bad  = { id = "b", disbaled = true }
  good = { id = "g", disabled = false }
}

output "caught_single" {
  value = try(convert(one(coalescelist(var.guard ? [local.bad] : [], [local.bad])), object({ id = string, disabled = optional(bool, false) })), local.good)
}

output "can_single" {
  value = can(convert(one(coalescelist(var.guard ? [local.bad] : [], [local.bad])), object({ id = string, disabled = optional(bool, false) })))
}

output "incompatible" {
  value = try(convert(one(coalescelist(
    var.guard ? [{ id = "true", disbaled = true }] : [],
    [{ id = "other", disbaled = true }],
  )), object({ id = bool, disabled = optional(bool, false) })), local.good)
}

output "wrapped_object" {
  value = try(convert({
    row = one(coalescelist(var.guard ? [local.bad] : [], [local.bad]))
  }, object({ row = object({ id = string, disabled = optional(bool, false) }) })).row, local.good)
}

output "wrapped_list" {
  value = try(convert([one(coalescelist(var.guard ? [local.bad] : [], [local.bad]))], list(object({ id = string, disabled = optional(bool, false) })))[0], local.good)
}

output "wrapped_type" {
  value = try(convert({
    row = try({ yes = { id = "true", disbaled = true } }[var.guard ? "yes" : "no"], { id = "invalid", disbaled = true })
  }, object({ row = object({ id = bool, disabled = optional(bool, false) }) })).row, local.good)
}

output "compatible_children" {
  value = can(convert([{
    row = try({ yes = { id = "true", disbaled = true } }[var.guard ? "yes" : "no"], { id = "false", disbaled = true })
  }], list(object({ row = object({ id = bool, disabled = optional(bool, false) }) }))))
}
