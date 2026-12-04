variable "pick" { type = bool }

locals {
  bad = { disbaled = true }
  neg = !var.pick
  rows = [
    { v = local.bad, keep = var.pick },
    { v = local.bad, keep = !var.pick },
  ]
}

output "inline" {
  type  = list(object({ disabled = optional(bool, false) }))
  value = [for r in [{ v = local.bad, keep = var.pick }, { v = local.bad, keep = !var.pick }] : r.v if r.keep]
}

output "hoisted_guard" {
  type  = list(object({ disabled = optional(bool, false) }))
  value = [for r in [{ v = local.bad, keep = var.pick }, { v = local.bad, keep = local.neg }] : r.v if r.keep]
}

output "hoisted_rows" {
  type  = list(object({ disabled = optional(bool, false) }))
  value = [for r in local.rows : r.v if r.keep]
}

output "shadow" {
  type  = list(list(object({ disabled = optional(bool, false) })))
  value = [for var in [0] : [for r in local.rows : r.v if r.keep]]
}

output "caught" {
  value = can(convert([for r in local.rows : r.v if r.keep], list(object({ disabled = optional(bool, false) }))))
}

output "captured" {
  type = map(list(object({ disabled = optional(bool, false) })))
  value = {
    required = flatten([for outer in [{ v = local.bad }] : [for keep in [var.pick, !var.pick] : outer.v if keep]])
    shadowed = flatten([for local in [{ v = local.bad }] : [for keep in [var.pick, !var.pick] : local.v if keep]])
    optional = flatten([for outer in [{ v = local.bad }] : [for keep in [var.pick, false] : outer.v if keep]])
  }
}
