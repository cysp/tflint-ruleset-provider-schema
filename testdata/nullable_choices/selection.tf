output "selected_object" {
  value = can(convert({ row = one([for r in concat(var.guard ? [local.good] : [], [local.bad]) : r if r.id == "b"]) }, object({ row = object({ id = string, disabled = optional(bool, false) }) })))
}

output "selected_map" {
  value = can(convert({ row = one([for r in concat(var.guard ? [local.good] : [], [local.bad]) : r if r.id == "b"]) }, map(object({ id = string, disabled = optional(bool, false) }))))
}

output "selected_list" {
  value = can(convert([one([for r in concat(var.guard ? [local.good] : [], [local.bad]) : r if r.id == "b"])], list(object({ id = string, disabled = optional(bool, false) }))))
}

output "selected_tuple" {
  value = can(convert([one([for r in concat(var.guard ? [local.good] : [], [local.bad]) : r if r.id == "b"])], tuple([object({ id = string, disabled = optional(bool, false) })])))
}

output "selected_default" {
  value = can(convert({ row = one([for r in concat(var.guard ? [local.good] : [], [local.bad]) : r if r.id == "b"]) }, object({ row = optional(object({ id = string, disabled = optional(bool, false) }), { id = "default" }) })))
}

output "ordinary_sibling" {
  type = object({ row = object({ id = string, disabled = optional(bool, false) }) })
  value = {
    sibling = true
    row     = try(one([for r in concat(var.guard ? [local.good] : [], [local.bad]) : r if r.id == "b"]), local.good)
  }
}
