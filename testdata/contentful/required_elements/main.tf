terraform {
  required_providers {
    contentful = {
      source  = "cysp/contentful"
      version = "~> 0.3.1"
    }
  }
}

provider "contentful" { access_token = "placeholder" }

variable "pick" { type = bool }

locals {
  required = [{ disabled = false }, { disbaled = true }]
  optional = var.pick ? [{ disabled = false }] : []
  fields = [
    { id = "first", name = "First", type = "Symbol", required = true, localized = false },
    { id = "second", name = "Second", type = "Symbol", required = true, localized = false, disbaled = true },
  ]
}

output "append" {
  type  = set(object({ disabled = optional(bool, false) }))
  value = concat(local.required, local.optional)
}

output "prepend" {
  type  = set(object({ disabled = optional(bool, false) }))
  value = concat(local.optional, local.required)
}

output "filtered" {
  type = set(object({ disabled = optional(bool, false) }))
  value = [for row in [
    { keep = true, field = { disabled = false } },
    { keep = var.pick, field = { disabled = false } },
    { keep = true, field = { disbaled = true } },
  ] : row.field if row.keep]
}

output "conditional_only" {
  type  = set(object({ disabled = optional(bool, false) }))
  value = concat([{ disabled = false }], var.pick ? [{ disbaled = true }] : [])
}

resource "contentful_content_type" "page" {
  space_id        = "example"
  environment_id  = "test"
  content_type_id = "page"
  name            = "Page"
  description     = ""
  display_field   = "first"
  fields = concat(var.pick ? [
    { id = "third", name = "Third", type = "Symbol", required = true, localized = false }
  ] : [], local.fields)
}

output "second" {
  value = one([for field in contentful_content_type.page.fields : field.disabled if field.id == "second"])
}

output "shifted_index" {
  type  = object({ disabled = optional(bool, false) })
  value = concat(local.optional, [{ disbaled = true }])[0]
}

output "same_list_type" {
  type  = set(object({ disabled = optional(bool, false) }))
  value = concat(tolist([{ disbaled = true }]), slice(tolist([{ disbaled = false }]), 0, var.pick ? 1 : 0))
}
