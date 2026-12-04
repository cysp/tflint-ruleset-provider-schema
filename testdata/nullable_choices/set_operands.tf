variable "tail" {
  type     = bool
  nullable = false
}

locals {
  ids   = concat(["b"], var.tail ? ["g"] : [])
  table = { b = local.bad, g = local.good }
}

output "folded_index" {
  value = try(convert(local.table[sort(tolist(setunion(local.ids)))[length(var.guard ? ["a"] : ["b"]) - 1]], object({ id = string, disabled = optional(bool, false) })), local.good)
}

output "folded_operand" {
  value = can(convert([for id in setunion(local.ids, ({ ids = ["b"], check = var.guard ? true : false }).ids) : local.table[id]], list(object({ id = string, disabled = optional(bool, false) }))))
}

output "caught_index" {
  value = try(convert(local.table[sort(tolist(setunion(local.ids)))[try(var.guard ? 0 : 0, 0)]], object({ id = string, disabled = optional(bool, false) })), local.good)
}

output "known_length" {
  type  = object({ id = string, disabled = optional(bool, false), tag = bool })
  value = try([merge(local.bad, { tag = var.tail })][length([var.guard]) - 1], merge(local.good, { tag = false }))
}
