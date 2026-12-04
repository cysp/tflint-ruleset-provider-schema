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
variable "nullable" { type = bool }
variable "hidden" {
  type      = bool
  sensitive = true
}

locals {
  bad      = { id = "m", name = "Main", type = "Symbol", localized = false, required = false, disbaled = true }
  ok       = { id = "z", name = "Other", type = "Symbol", localized = false, required = false, disabled = true }
  pick     = var.pick
  selected = [for r in [{ v = local.bad, keep = local.pick }, { v = local.bad, keep = !local.pick }] : r.v if r.keep]
}

resource "contentful_content_type" "page" {
  space_id        = "example"
  environment_id  = "test"
  content_type_id = "page"
  name            = "Page"
  description     = ""
  display_field   = "m"
  fields          = local.selected
}

output "managed" { value = [for f in contentful_content_type.page.fields : f.disabled] }

output "selected" {
  type  = list(object({ id = string, name = string, type = string, localized = bool, required = bool, disabled = optional(bool, false) }))
  value = local.selected
}

output "by_position" {
  type  = object({ id = string, name = string, type = string, localized = bool, required = bool, disabled = optional(bool, false) })
  value = one([for i, v in [local.bad, local.bad] : v if(i == 0) == var.pick])
}

output "different" {
  type  = list(object({ id = string, name = string, type = string, localized = bool, required = bool, disabled = optional(bool, false) }))
  value = [for r in [{ v = local.bad, keep = var.pick }, { v = local.ok, keep = !var.pick }] : r.v if r.keep]
}

output "caught" {
  value = can(convert([for r in [{ v = local.bad, keep = var.nullable }, { v = local.bad, keep = !var.nullable }] : r.v if r.keep], list(object({ id = string, name = string, type = string, localized = bool, required = bool, disabled = optional(bool, false) }))))
}

output "protected" {
  sensitive = true
  type      = list(object({ id = string, name = string, type = string, localized = bool, required = bool, disabled = optional(bool, false) }))
  value     = [for r in [{ v = local.bad, keep = var.hidden }, { v = local.ok, keep = !var.hidden }] : r.v if r.keep]
}

output "independent" {
  type  = list(object({ id = string, name = string, type = string, localized = bool, required = bool, disabled = optional(bool, false) }))
  value = [for keep in [var.pick, var.nullable == false] : local.bad if keep]
}

output "nullable_match" {
  type  = list(object({ id = string, name = string, type = string, localized = bool, required = bool, disabled = optional(bool, false) }))
  value = [for k in [true, false] : local.bad if k == var.nullable]
}

locals {
  permuted = [for r in [
    { v = local.bad, keep = var.pick }, { v = local.ok, keep = true }, { v = local.bad, keep = !var.pick }
  ] : r.v if r.keep]
  copies = [for guard in [true, false, true] : local.bad if guard == var.pick]
}

resource "contentful_content_type" "permuted" {
  space_id        = "example"
  environment_id  = "test"
  content_type_id = "permuted"
  name            = "Permuted"
  description     = ""
  display_field   = "m"
  fields          = local.permuted
}

output "managed_order" { value = [for f in contentful_content_type.permuted.fields : [f.id, f.disabled]] }

output "moved" {
  type  = list(object({ id = string, name = string, type = string, localized = bool, required = bool, disabled = optional(bool, false) }))
  value = local.permuted
}

output "first" {
  type  = object({ id = string, name = string, type = string, localized = bool, required = bool, disabled = optional(bool, false) })
  value = local.permuted[0]
}

output "copies" {
  type  = list(object({ id = string, name = string, type = string, localized = bool, required = bool, disabled = optional(bool, false) }))
  value = local.copies
}

output "sole_copy" {
  type  = object({ id = string, name = string, type = string, localized = bool, required = bool, disabled = optional(bool, false) })
  value = try(one(local.copies), local.ok)
}

output "caught_order" {
  value = can(convert([for r in [
    { v = { disbaled = true }, keep = var.nullable },
    { v = { disabled = true }, keep = true },
    { v = { disbaled = true }, keep = !var.nullable }
  ] : r.v if r.keep], list(object({ disabled = optional(bool, false) }))))
}

output "incompatible" {
  value = can(convert([for r in [
    { v = { disbaled = true }, keep = true },
    { v = { disabled = "invalid" }, keep = var.pick }
  ] : r.v if r.keep], list(object({ disabled = optional(bool, false) }))))
}
