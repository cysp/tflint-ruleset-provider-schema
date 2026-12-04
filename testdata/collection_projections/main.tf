# A null guard can fail even though the same row survives either Boolean value.
variable "pick" {
  type = bool
}
variable "hidden" {
  type      = bool
  sensitive = true
  nullable  = false
}

locals {
  bad  = { id = "b", disbaled = true }
  good = { id = "g", disabled = false }
  rows = [
    { key = "z", keep = true, row = local.bad },
    { key = "a", keep = var.pick, row = local.good },
    { key = "z", keep = true, row = local.good },
  ]
  grouped = { for r in local.rows : r.key => r.row... if r.keep }
  optional = [
    { keep = true, row = local.good },
    { keep = var.hidden, row = local.bad },
  ]
}

output "splat" {
  type  = list(object({ id = string, disabled = optional(bool, false) }))
  value = [for r in local.rows : r if r.keep][*].row
}

output "group" {
  type  = list(object({ id = string, disabled = optional(bool, false) }))
  value = local.grouped["z"]
}

output "flattened" {
  type  = list(object({ id = string, disabled = optional(bool, false) }))
  value = flatten(values(local.grouped))
}

output "first" {
  type  = object({ id = string, disabled = optional(bool, false) })
  value = flatten(values(local.grouped))[0]
}

output "optional_splat" {
  sensitive = true
  type      = list(object({ id = string, disabled = optional(bool, false) }))
  value     = [for r in local.optional : r if r.keep][*].row
}

output "optional_group" {
  sensitive = true
  type      = list(object({ id = string, disabled = optional(bool, false) }))
  value     = { for r in local.optional : "section" => r.row... if r.keep }["section"]
}

output "optional_flattened" {
  sensitive = true
  type      = list(object({ id = string, disabled = optional(bool, false) }))
  value     = flatten(values({ for r in local.optional : "section" => r.row... if r.keep }))
}

output "nullable" {
  sensitive = true
  type      = list(object({ id = string, disabled = optional(bool, false) }))
  value     = (var.hidden ? local.bad : null)[*]
}

output "failed_projection" {
  sensitive = true
  value = can(convert([for r in [
    { keep = true, data = { row = local.bad } },
    { keep = var.hidden, data = {} },
  ] : r.data if r.keep][*].row, list(object({ id = string, disabled = optional(bool, false) }))))
}

locals { fields = concat(var.pick ? [local.good] : [], [local.bad]) }

output "selected" {
  type  = object({ id = string, disabled = optional(bool, false) })
  value = one([for f in local.fields : f if f.id == "b"])
}

output "optional_selection" {
  sensitive = true
  type      = object({ id = string, disabled = optional(bool, false) })
  value     = one([for f in concat(var.hidden ? [local.bad] : [], [local.good]) : f if f.id == "b"])
}

output "multiple_matches" {
  sensitive = true
  value     = can(convert(one([for f in concat(var.hidden ? [local.bad] : [], [local.bad]) : f if f.id == "b"]), object({ id = string, disabled = optional(bool, false) })))
}

output "caught_selected" {
  sensitive = true
  value     = can(convert(one([for f in concat(var.hidden ? [local.good] : [], [local.bad]) : f if f.id == "b"]), object({ id = string, disabled = optional(bool, false) })))
}

output "finite_selection" {
  sensitive = true
  type      = object({ id = string, disabled = optional(bool, false) })
  value = one([for f in concat(var.hidden ? [local.bad] : [merge(local.bad, { disbaled = false })], var.pick ? [local.good] : []) :
    f if f.id == "b"
  ])
}

output "finite_optional" {
  sensitive = true
  type      = object({ id = string, disabled = optional(bool, false) })
  value = one([for f in concat(var.hidden ? [local.bad] : [merge(local.bad, { id = "other" })], var.pick ? [local.good] : []) :
    f if f.id == "b"
  ])
}

locals {
  wrapped = { nested = local.bad }
  mixed   = concat(var.hidden ? [local.wrapped] : [], [{}, local.wrapped])
}

output "failed_required_row" {
  sensitive = true
  value     = can(convert([for r in local.mixed : r.nested], list(object({ id = string, disabled = optional(bool, false) }))))
}

output "excluded_failure" {
  sensitive = true
  value     = can(convert([for r in local.mixed : r.nested if false], list(object({ id = string, disabled = optional(bool, false) }))))
}

output "failed_arm" {
  sensitive = true
  type      = list(object({ id = string, disabled = optional(bool, false) }))
  value     = try([for r in local.mixed : r.nested], [local.bad])
}
