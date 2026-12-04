terraform {
  required_providers {
    contentful = {
      source  = "cysp/contentful"
      version = "~> 0.3.1"
    }
  }
}
provider "contentful" { access_token = "placeholder" }

variable "pick" {
  type     = bool
  nullable = false
}

variable "nums" {
  type    = set(number)
  default = []
}

locals {
  bad      = { id = "m", disbaled = true }
  good     = { id = "z", disabled = true }
  table    = { m = local.bad, z = local.good }
  optional = var.pick ? ["z"] : []
  ids      = setunion(toset(["m"]), toset(local.optional))

  operands = [toset(concat(["m"], local.optional)), toset(["m"])]
  expanded = [for k in sort(tolist(setunion(local.operands...))) : local.table[k]]
  inline   = [for k in sort(tolist(setunion(local.ids, convert([], set(number))))) : local.table[k]]
  control  = [for k in sort(tolist(setunion(toset(concat(["m"], local.optional)), var.nums))) : local.table[k]]
  members  = [contains(local.ids, "m") ? local.bad : local.good]
  length   = [length(local.ids) > 0 ? local.bad : local.good]
}

output "expanded" {
  type  = list(object({ id = string, disabled = optional(bool, false) }))
  value = local.expanded
}
output "inline" {
  type  = list(object({ id = string, disabled = optional(bool, false) }))
  value = local.inline
}
output "control" {
  type  = list(object({ id = string, disabled = optional(bool, false) }))
  value = local.control
}
output "members" {
  type  = list(object({ id = string, disabled = optional(bool, false) }))
  value = local.members
}
output "length" {
  type  = list(object({ id = string, disabled = optional(bool, false) }))
  value = local.length
}

output "predicates" {
  type = map(object({ id = string, disabled = optional(bool, false) }))
  value = {
    absent     = !contains(local.ids, "absent") ? local.bad : local.good
    optional   = contains(local.ids, "z") ? local.bad : local.good
    optional_n = length(local.ids) > 1 ? local.bad : local.good
    upper      = 3 > length(local.ids) ? local.bad : local.good
    exact      = length(local.ids) == 1 ? local.bad : local.good
  }
}

output "private" {
  sensitive = true
  type      = object({ id = string, disabled = optional(bool, false) })
  value     = contains(local.ids, sensitive(var.pick ? "m" : "absent")) ? local.bad : local.good
}

output "optional_first" {
  type  = object({ id = string, disabled = optional(bool, false) })
  value = { a = local.good, m = local.bad }[sort(tolist(setunion([toset(["m"]), toset(var.pick ? ["a"] : [])]...)))[0]]
}

output "incompatible" {
  value = can(convert([for k in setunion(local.ids, convert([], set(object({ id = string })))) : local.table[k]], list(object({ id = string, disabled = optional(bool, false) }))))
}

locals {
  field = { name = "Field", type = "Symbol", required = false, localized = false }
}
resource "contentful_content_type" "page" {
  space_id        = "example"
  environment_id  = "test"
  content_type_id = "page"
  name            = "Page"
  description     = ""
  display_field   = "m"
  fields          = [for row in local.expanded : merge(local.field, row)]
}

output "managed" { value = [for f in contentful_content_type.page.fields : [f.id, tostring(f.disabled)]] }

output "bounds" {
  type = map(object({ id = string, disabled = optional(bool, false) }))
  value = {
    minimum    = length(local.ids) >= 1 ? local.bad : local.good
    maximum    = length(local.ids) <= 2 ? local.bad : local.good
    impossible = length(local.ids) < 1 ? local.good : local.bad
  }
}

output "nullable_operand" {
  value = can(convert([for k in setunion([toset(["m"]), var.pick ? toset(null) : toset(["m"])]...) : local.table[k]], list(object({ id = string, disabled = optional(bool, false) }))))
}

output "protected_operand" {
  sensitive = true
  type      = list(object({ id = string, disabled = optional(bool, false) }))
  value     = [for k in sort(tolist(setsubtract([toset(["m", "z"]), toset(sensitive(var.pick) ? ["m"] : [])]...))) : local.table[k]]
}

output "other_operations" {
  type = map(list(object({ id = string, disabled = optional(bool, false) })))
  value = {
    intersection = [for k in setintersection(toset(["m"]), local.operands...) : local.table[k]]
    subtraction  = [for k in setsubtract([local.ids, toset(["z"])]...) : local.table[k]]
    empty        = [contains(setintersection(local.ids, toset(["absent"])), "m") ? local.good : local.bad]
  }
}

output "optional_arity" {
  value = can(convert([for k in setunion((var.pick ? [toset(["m"])] : [])...) : local.table[k]], list(object({ id = string, disabled = optional(bool, false) }))))
}
