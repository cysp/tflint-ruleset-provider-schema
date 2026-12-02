locals {
  misspelled = { items = { type = "Symbol", validatons = [] } }
  correct    = { items = { type = "Symbol", validations = [] } }

  array_fields = [for id in ["tags"] : merge({
    id        = id
    name      = title(id)
    type      = "Array"
    required  = false
    localized = false
    omitted   = { internal = true, external = false }[var.audience]
  }, [local.misspelled, local.correct]...)]
}

resource "contentful_content_type" "arrays" {
  space_id        = "example"
  environment_id  = "test"
  content_type_id = "arrays"
  name            = "Arrays"
  description     = ""
  display_field   = "tags"
  fields          = local.array_fields
}

output "array_items" {
  value = {
    authored_typo       = contains(keys(local.array_fields[0].items), "validatons")
    planned_validations = contentful_content_type.arrays.fields[0].items.validations
  }
  sensitive = true
}
