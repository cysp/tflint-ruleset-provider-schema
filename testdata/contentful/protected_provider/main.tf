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
  type      = bool
  sensitive = true
  nullable  = false
}

locals {
  field = { name = "Field", type = "Symbol", required = false, localized = false }
  optional = var.pick ? [
    merge(local.field, { id = "optional", ommitted = true })
  ] : []
}

resource "contentful_content_type" "page" {
  space_id        = "example"
  environment_id  = "test"
  content_type_id = "page"
  name            = "Page"
  description     = ""
  display_field   = "title"
  fields = concat(local.optional, [
    merge(local.field, { id = "title" }),
    merge(local.field, { id = "gallery", disbaled = true }),
  ])
}

output "flags" {
  sensitive = true
  value = {
    for field in contentful_content_type.page.fields : field.id => {
      disabled = field.disabled
      omitted  = field.omitted
    }
  }
}
