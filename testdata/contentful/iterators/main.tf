terraform {
  required_providers {
    contentful = {
      source  = "cysp/contentful"
      version = "~> 0.3.1"
    }
  }
}
provider "contentful" { access_token = "placeholder" }

resource "terraform_data" "unknown" { input = "placeholder" }

locals {
  gallery = { id = "gallery", name = "Gallery", type = "Symbol", required = false, localized = false }
}

resource "contentful_content_type" "concatenated" {
  for_each        = toset(["article", "author"])
  space_id        = "example"
  environment_id  = "test"
  content_type_id = "concat-${each.key}"
  name            = title(each.key)
  description     = ""
  display_field   = "gallery"
  # Validation runs before each.key is bound. Defer the required fields until then.
  fields = each.key != "" ? concat(
    [merge(local.gallery, { id = "title" })],
    [merge({ (startswith(each.key, "art") ? "ommitted" : "omitted") = true }, local.gallery)]
  ) : null
}

resource "contentful_content_type" "selected" {
  for_each = { for id in ["article", "author"] : id => {
    key     = startswith(id, "art") ? "ommitted" : "omitted"
    sibling = terraform_data.unknown.output
  } }
  space_id        = "example"
  environment_id  = "test"
  content_type_id = "selected-${each.key}"
  name            = title(each.key)
  description     = ""
  display_field   = "gallery"
  fields          = each.key != "" ? [merge({ (each.value.key) = true }, local.gallery)] : null
}

output "omitted" {
  value = {
    concat   = { for key, model in contentful_content_type.concatenated : key => model.fields[1].omitted }
    selected = { for key, model in contentful_content_type.selected : key => model.fields[0].omitted }
  }
}
