terraform {
  required_providers {
    contentful = {
      source  = "cysp/contentful"
      version = "~> 0.3.1"
    }
  }
}

provider "contentful" { access_token = "placeholder" }

# Both Boolean values select the same bad row. Null can still reach a fallback.
variable "pick" {
  type = bool
}

variable "private_pick" {
  type      = bool
  nullable  = false
  sensitive = true
}

locals {
  bad        = { id = "a", name = "A", type = "Symbol", required = false, localized = false, disbaled = true }
  good       = { id = "a", name = "A", type = "Symbol", required = false, localized = false, disabled = true }
  table      = { a = local.bad }
  key        = var.pick ? "a" : "missing"
  secret_key = var.private_pick ? "a" : "missing"
}

resource "contentful_content_type" "example" {
  space_id        = "example"
  environment_id  = "test"
  content_type_id = "example"
  name            = "Example"
  description     = ""
  display_field   = "a"
  fields          = coalescelist(var.pick ? [local.bad] : [], [local.bad])
}

output "provider_flag" { value = one(contentful_content_type.example.fields).disabled }

output "shared" {
  type = list(object({ disabled = optional(bool, false), id = string, name = string, type = string, required = bool, localized = bool }))
  value = [
    try(local.table[local.key], local.bad),
    lookup(local.table, local.key, local.bad),
  ]
}

output "list" {
  type  = list(object({ disabled = optional(bool, false), id = string, name = string, type = string, required = bool, localized = bool }))
  value = coalescelist(var.pick ? [local.bad] : [], [local.bad])
}

output "mixed" {
  type = list(object({ disabled = optional(bool, false), id = string, name = string, type = string, required = bool, localized = bool }))
  value = [
    try(local.table[local.key], local.good),
    lookup(local.table, local.key, local.good),
    one(coalescelist(var.pick ? [local.bad] : [], [local.good])),
  ]
}

output "private" {
  type      = list(object({ disabled = optional(bool, false), id = string, name = string, type = string, required = bool, localized = bool }))
  sensitive = true
  value = [
    try(local.table[local.secret_key], local.bad),
    lookup(local.table, local.secret_key, local.bad),
    try(local.table[local.secret_key], local.good),
    lookup(local.table, local.secret_key, local.good),
  ]
}

output "failed" {
  sensitive = true
  value = can(convert(coalescelist([local.bad], [[local.good]][var.private_pick ? 0 : 1]), list(object({
    id = string, name = string, type = string, required = bool, localized = bool, disabled = optional(bool, false)
  }))))
}

output "public_lookup" {
  sensitive = true
  type      = list(object({ disabled = optional(bool, false), id = string, name = string, type = string, required = bool, localized = bool }))
  value = [
    lookup(local.table, "a", tostring(var.private_pick)),
    lookup({ a = local.bad, other = jsonencode(var.private_pick) }, "a", {}),
  ]
}

output "lookup_can_fail" {
  sensitive = true
  value = can(convert(lookup(local.table, "a", [[local.good]][var.private_pick ? 0 : 1]), object({
    id = string, name = string, type = string, required = bool, localized = bool, disabled = optional(bool, false)
  })))
}
