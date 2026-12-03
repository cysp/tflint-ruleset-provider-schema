terraform {
  required_providers {
    contentful = {
      source  = "cysp/contentful"
      version = "~> 0.3.1"
    }
  }
}

provider "contentful" { access_token = "placeholder" }

resource "terraform_data" "pending" {}

locals {
  visibility = { title = { disabled = true }, other = sensitive({}) }
  field      = { id = "status", name = "Status", type = "Symbol", required = true, localized = false }
}

resource "contentful_content_type" "page" {
  space_id        = "example"
  environment_id  = "test"
  content_type_id = "page"
  name            = "Page"
  description     = ""
  display_field   = "status"
  fields = try(
    [merge(local.field, local.visibility["status"])],
    [merge(local.field, { disbaled = true })],
  )
}

output "provider_disabled" {
  value     = contentful_content_type.page.fields[0].disabled
  sensitive = true
}

output "declared" {
  type = object({ disabled = optional(bool, false) })
  value = try(
    local.visibility["status"],
    { disbaled = true },
  )
  sensitive = true
}

output "explicit" {
  value = try(
    local.visibility["status"],
    convert({ disbaled = true }, object({ disabled = optional(bool, false) })),
  )
  sensitive = true
}

variable "private_key" {
  type      = string
  default   = "status"
  sensitive = true
}

locals {
  private_visibility = { title = local.visibility, status = {} }[var.private_key]
}
