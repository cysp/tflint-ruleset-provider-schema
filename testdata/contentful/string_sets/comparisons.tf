variable "extra_mark" { type = string }

locals {
  field_options = {
    status = { include = true, options = local.required }
    body   = { include = var.extra_mark == "bold", options = local.safe }
  }
  by_mark    = [for id in sort(tolist(setunion(toset(["status"]), toset(var.extra_mark == "bold" ? ["body"] : [])))) : local.field_options[id].options]
  bool_table = { status = { v = local.required, keep = true }, body = { v = local.safe, keep = var.pick } }
  by_bool    = [for id in sort(tolist(setunion(toset(["status"]), toset(tostring(var.pick) == "true" ? ["body"] : [])))) : local.bool_table[id].v]
}

resource "contentful_content_type" "by_mark" {
  space_id        = "example"
  environment_id  = "test"
  content_type_id = "by_mark"
  name            = "By mark"
  description     = ""
  display_field   = "m"
  fields          = local.by_mark
}

output "mark_flags" { value = [for field in contentful_content_type.by_mark.fields : field.disabled] }

output "by_mark" {
  type  = list(object({ id = string, name = string, type = string, required = bool, localized = bool, disabled = optional(bool, false), omitted = optional(bool, false) }))
  value = local.by_mark
}

output "by_bool" {
  type  = list(object({ id = string, name = string, type = string, required = bool, localized = bool, disabled = optional(bool, false), omitted = optional(bool, false) }))
  value = local.by_bool
}

output "protected_guard" {
  sensitive = true
  type      = list(object({ id = string, name = string, type = string, required = bool, localized = bool, disabled = optional(bool, false), omitted = optional(bool, false) }))
  value     = [for id in sort(tolist(setunion(toset(["body"]), toset(sensitive(var.extra_mark) == "bold" ? ["status"] : [])))) : local.field_options[id].options]
}

output "guard_failures" {
  value = {
    caught = can(convert(local.field_options[length(var.extra_mark) > 0 ? "status" : "body"].options, object({ id = string, name = string, type = string, required = bool, localized = bool, disabled = optional(bool, false), omitted = optional(bool, false) })))
    short  = try((var.extra_mark == null || length(var.extra_mark) > 0) ? convert(local.required, object({ id = string, name = string, type = string, required = bool, localized = bool, disabled = optional(bool, false), omitted = optional(bool, false) })).disabled : false, null)
  }
}
