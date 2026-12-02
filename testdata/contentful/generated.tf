variable "audience" {
  type      = string
  default   = "internal"
  sensitive = true
}

resource "contentful_content_type" "generated" {
  space_id        = "example"
  environment_id  = "test"
  content_type_id = "generated"
  name            = "Generated"
  description     = ""
  display_field   = "title"
  fields = [for id in ["title", "subtitle"] : {
    id        = id
    name      = title(id)
    type      = "Symbol"
    required  = id == "title"
    localized = false
    ommitted  = { internal = true, external = false }[var.audience]
  } if var.enabled]
}

variable "enabled" {
  type    = bool
  default = true
}

resource "contentful_content_type" "merged" {
  space_id        = "example"
  environment_id  = "test"
  content_type_id = "merged"
  name            = "Merged"
  description     = ""
  display_field   = "title"
  fields = [for id in ["title", "subtitle"] : merge({
    id        = id
    name      = title(id)
    type      = "Symbol"
    required  = id == "title"
    localized = false
    }, {
    ommitted = { internal = true, external = false }[var.audience]
  }) if var.enabled]
}

output "generated_omitted" {
  value = {
    literal = [for field in contentful_content_type.generated.fields : field.omitted]
    merged  = [for field in contentful_content_type.merged.fields : field.omitted]
  }
  sensitive = true
}
