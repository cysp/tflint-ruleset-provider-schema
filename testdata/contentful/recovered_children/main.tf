terraform {
  required_providers {
    contentful = {
      source  = "cysp/contentful"
      version = "~> 0.3.1"
    }
  }
}

provider "contentful" { access_token = "placeholder" }

variable "q" { type = bool }

variable "hidden" {
  type      = bool
  sensitive = true
}

locals {
  base    = { name = "Example", type = "Symbol", required = false, localized = false }
  bad     = merge(local.base, { id = "m", disbaled = true })
  healthy = merge(local.base, { id = "z", disabled = true })
  chosen  = try([local.bad][var.q ? 0 : 0], local.healthy)
}

resource "contentful_content_type" "example" {
  space_id        = "example"
  environment_id  = "test"
  content_type_id = "example"
  name            = "Example"
  description     = ""
  display_field   = "a"
  fields          = reverse([local.chosen])
}

output "provider_row" {
  value = { for f in contentful_content_type.example.fields : f.id => f.disabled }
}

output "reversed" {
  type  = object({ id = string, disabled = optional(bool, false), name = string, type = string, required = bool, localized = bool })
  value = one(reverse([local.chosen]))
}

output "loop" {
  type  = object({ id = string, disabled = optional(bool, false), name = string, type = string, required = bool, localized = bool })
  value = one([for row in [local.chosen] : row])
}

output "caught" {
  value = can(convert(one(reverse([local.chosen])), object({
    id = string, disabled = optional(bool, false), name = string, type = string, required = bool, localized = bool
  })))
}

output "protected_choice" {
  sensitive = true
  type      = object({ id = string, disabled = optional(bool, false), name = string, type = string, required = bool, localized = bool })
  value     = one(reverse([try([local.bad][var.hidden ? 0 : 0], local.healthy)]))
}

output "partial" {
  type  = object({ id = string, disabled = optional(bool, false), tag = bool })
  value = one(reverse([merge({ id = "m", disbaled = true }, { tag = var.q })]))
}

output "collections" {
  type = list(list(object({ id = string, disabled = optional(bool, false), name = string, type = string, required = bool, localized = bool })))
  value = [
    [for field in reverse([local.chosen]) : field],
    [local.chosen][*],
    values({ field = local.chosen }),
    flatten([[local.chosen]]),
  ]
}

output "common_key" {
  type  = list(object({ id = string, disabled = optional(bool, false), name = string, type = string, required = bool, localized = bool }))
  value = reverse([try([local.bad][var.q ? 0 : 0], merge(local.bad, { id = "x" }))])
}

output "optional_tuple" {
  type  = list(object({ id = string, disabled = optional(bool, false), name = string, type = string, required = bool, localized = bool }))
  value = flatten([try([[local.bad]][var.q ? 0 : 0], [])])
}

output "nested_member" {
  type  = object({ id = string, disabled = optional(bool, false), name = string, type = string, required = bool, localized = bool })
  value = one([for r in [{ field = local.chosen }] : r.field])
}

output "mixed_flatten" {
  type  = list(object({ id = string, disabled = optional(bool, false), name = string, type = string, required = bool, localized = bool }))
  value = flatten([try([local.bad][var.q ? 0 : 0], [local.healthy])])
}

output "selection_calls" {
  type = list(object({ id = string, disabled = optional(bool, false), name = string, type = string, required = bool, localized = bool }))
  value = [
    element([local.chosen], 0),
    one(slice([local.chosen], 0, 1)),
    zipmap(["chosen"], [local.chosen]).chosen,
    element([local.chosen, local.bad], -1),
    element(try([[local.healthy, local.bad]][var.q ? 0 : 0], [local.bad]), -1),
    try(element([local.bad], var.q ? 0 : 0), local.healthy),
  ]
}

output "unsupported_call" {
  type  = object({ id = string, disabled = optional(bool, false), name = string, type = string, required = bool, localized = bool })
  value = jsondecode(jsonencode(local.chosen))
}

output "private_element" {
  sensitive = true
  type      = object({ id = string, disabled = optional(bool, false), name = string, type = string, required = bool, localized = bool })
  value     = element([try([local.bad][var.hidden ? 0 : 0], local.healthy)], 0)
}

output "deferred_element" {
  type  = object({ id = string, disabled = optional(bool, false), name = string, type = string, required = bool, localized = bool })
  value = element([local.chosen, local.healthy], substr(uuid(), 0, 1) == "a" ? 0 : 1)
}

resource "contentful_content_type" "selection" {
  space_id        = "example"
  environment_id  = "test"
  content_type_id = "selection"
  name            = "Selection"
  description     = ""
  display_field   = "m"
  fields = [
    element([local.chosen], 0),
    merge(jsondecode(jsonencode(local.chosen)), { id = "opaque" }),
    merge(jsondecode(local.bag.encoded), { id = "fixed" }),
  ]
}

output "managed_element" {
  value = { for f in contentful_content_type.selection.fields : f.id => f.disabled }
}

locals {
  lengths = try([[true, true]][var.q ? 0 : 0], [])
}

output "length_guard" {
  type  = object({ disabled = optional(bool, false) })
  value = length(local.lengths) > 0 ? { disbaled = true } : { disabled = false }
}

output "bounded_length" {
  type  = object({ disabled = optional(bool, false) })
  value = length(local.lengths) <= 2 ? { disbaled = true } : { disabled = false }
}

output "can_guard" {
  type  = object({ disabled = optional(bool, false) })
  value = can([local.bad][var.q ? 0 : 0]) ? { disbaled = true } : { disabled = false }
}

variable "tag" { type = string }
variable "only_json" { type = bool }

locals {
  key  = try(["a"][var.q ? 0 : 0], "b")
  bag  = { encoded = jsonencode(local.bad), recovered = local.chosen, tag = var.tag }
  rows = [local.chosen, merge(local.bad, { id = var.tag }), local.bad]
}

output "fixed_children" {
  type = list(object({ id = string, disabled = optional(bool, false), name = string, type = string, required = bool, localized = bool }))
  value = [
    jsondecode(local.bag.encoded),
    element(local.rows, 1),
    one(slice(local.rows, 2, 3)),
    zipmap(["first", "second", "third"], local.rows).third,
    local.key == local.key ? local.bad : local.healthy,
    can([var.q][4]) ? local.healthy : local.bad,
  ]
}

output "coercion" {
  type  = object({ id = string, disabled = optional(bool, false), name = string, type = string, required = bool, localized = bool })
  value = jsonencode(true ? 1 : try([1][var.q ? 0 : 0], "string")) == "1" ? local.bad : local.healthy
}

output "scoped" {
  type  = list(object({ id = string, disabled = optional(bool, false), name = string, type = string, required = bool, localized = bool }))
  value = [for row in [local.bad, local.healthy] : element([try([row][var.q ? 0 : 0], local.healthy)], 0)]
}

locals {
  token    = try(["ß"][var.q ? 0 : 0], "é")
  mixed    = try(["42"][var.q ? 0 : 0], "é")
  fallback = { id = "ok", disabled = true }
  ascii    = try(["x"][var.q ? 0 : 0], "y")
}

output "unavailable_calls" {
  type = map(object({ id = string, disabled = optional(bool, false) }))
  value = {
    invalid = try({ id = format("%d", local.token), disbaled = true }, local.fallback)
    masked  = try({ id = tostring(length([format("%d", local.token)])), disbaled = true }, local.fallback)
    can     = can(format("%d", local.token)) ? { id = "bad", disbaled = true } : local.fallback
    ascii   = try({ id = format("%d", local.ascii), disbaled = true }, local.fallback)
    valid   = try({ id = format("%s", local.token), disbaled = true }, local.fallback)
    erased  = try({ id = element([format("%d", upper(local.token)), "bad"], 1), disbaled = true }, local.fallback)
    usable  = can(format("%s", local.token)) ? { id = "bad", disbaled = true } : local.fallback
    mixed   = can({ value = format("%d", upper(local.mixed)), selected = "ok" }.selected) ? { id = "bad", disbaled = true } : local.fallback
    lexical = one([for local in [{ token = "12", unused = var.tag, bad = { id = "bad", disbaled = true }, ok = local.fallback }] : can(format("%d", local.token)) ? local.bad : local.ok])
    varying = one([for local in [{ token = var.q == null ? "no" : "12", unused = var.tag, bad = { id = "bad", disbaled = true }, ok = local.fallback }] : can(format("%d", local.token)) ? local.bad : local.ok])
  }
}
