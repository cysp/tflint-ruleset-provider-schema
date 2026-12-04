terraform {
  required_providers {
    contentful = {
      source  = "cysp/contentful"
      version = "~> 0.3.1"
    }
  }
}
provider "contentful" { access_token = "placeholder" }

resource "contentful_content_type" "example" {
  space_id        = "example"
  environment_id  = "test"
  content_type_id = "example"
  name            = "Example"
  description     = ""
  display_field   = "keep"
  fields = [for k in setintersection(local.left, local.right) : merge({
    id = k, name = "Field", type = "Symbol", required = false, localized = false
  }, local.bad)]
}

output "managed_flags" {
  value = [for field in contentful_content_type.example.fields : field.disabled]
}
