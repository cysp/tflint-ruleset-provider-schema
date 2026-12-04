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
