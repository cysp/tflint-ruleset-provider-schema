terraform {
  required_providers {
    contentful = {
      source  = "cysp/contentful"
      version = "~> 0.3.1"
    }
  }
}

provider "contentful" {
  access_token = "placeholder"
}

locals {
  subtitle = {
    id        = "subtitle"
    name      = "Subtitle"
    type      = "Symbol"
    required  = false
    localized = false
  }
  delivery = {
    internal = { ommitted = true }
  }
}

resource "contentful_content_type" "page" {
  for_each = { article = { min = 8, max = 80 } }

  space_id        = "example"
  environment_id  = "test"
  content_type_id = each.key
  name            = title(each.key)
  description     = ""
  display_field   = "title"
  fields = [
    { id = "title", name = "Title", type = "Symbol", required = true, localized = false },
    merge(local.subtitle, local.delivery.internal, {
      validations = [jsonencode({ size = each.value })]
    }),
  ]
}

output "subtitle_omitted" {
  value = contentful_content_type.page["article"].fields[1].omitted
}
