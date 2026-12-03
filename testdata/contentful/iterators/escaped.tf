locals {
  encoded_fields = {
    a = base64encode(jsonencode([merge(local.gallery, { omitted = true })]))
    b = base64encode(jsonencode([merge(local.gallery, { ommitted = true })]))
  }
}

resource "contentful_content_type" "escaped" {
  for_each        = local.encoded_fields
  space_id        = "example"
  environment_id  = "test"
  content_type_id = "escaped-${each.key}"
  name            = title(each.key)
  description     = ""
  display_field   = "gallery"
  _ {
    fields = each.key == "a" ? [merge(local.gallery, { omitted = true })] : jsondecode(base64decode(each.value))
  }
}

output "escaped" {
  value = { for key, model in contentful_content_type.escaped : key => model.fields[0].omitted }
}
