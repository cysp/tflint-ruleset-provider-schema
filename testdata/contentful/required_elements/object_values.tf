locals {
  entries = [
    { rank = "z", keep = true, row = local.fields[1] },
    { rank = "a", keep = var.pick, row = local.fields[0] },
  ]
  by_rank = { for entry in local.entries : entry.rank => entry.row if entry.keep }
  rows    = values(local.by_rank)
}

resource "contentful_content_type" "ranked" {
  space_id        = "example"
  environment_id  = "test"
  content_type_id = "ranked"
  name            = "Ranked"
  description     = ""
  display_field   = "second"
  fields          = local.rows
}

output "field_order" {
  value = [for f in contentful_content_type.ranked.fields : f.id]
}

output "ranked_flag" {
  value = one([for f in contentful_content_type.ranked.fields : f.disabled if f.id == "second"])
}

output "ranked_rows" {
  type  = list(object({ id = string, name = string, type = string, required = bool, localized = bool, disabled = optional(bool, false) }))
  value = local.rows
}

resource "contentful_content_type" "reversed" {
  space_id        = "example"
  environment_id  = "test"
  content_type_id = "reversed"
  name            = "Reversed"
  description     = ""
  display_field   = "second"
  fields          = reverse(local.rows)
}

output "reversed_fields" {
  value = [for f in contentful_content_type.reversed.fields : [f.id, tostring(f.disabled)]]
}

output "reversed_rows" {
  type  = list(object({ id = string, name = string, type = string, required = bool, localized = bool, disabled = optional(bool, false) }))
  value = reverse(local.rows)
}

output "fixed_after_reverse" {
  type  = object({ id = string, name = string, type = string, required = bool, localized = bool, disabled = optional(bool, false) })
  value = reverse(local.rows)[0]
}

locals {
  invalid_required = { for e in local.entries : e.rank => merge(e.row, { note = [] }) if e.keep }
  invalid_optional = { for e in local.entries : e.rank => merge(e.row, { flag = e.rank == "a" ? "invalid" : "true" }) if e.keep }
}

output "required_conversion" {
  value = can(convert(reverse(values(local.invalid_required)), list(object({
    id = string, name = string, type = string, required = bool, localized = bool, disabled = optional(bool, false), note = string
  }))))
}

output "optional_conversion" {
  value = can(convert(reverse(values(local.invalid_optional)), list(object({
    id = string, name = string, type = string, required = bool, localized = bool, disabled = optional(bool, false), flag = bool
  }))))
}

resource "contentful_content_type" "grouped" {
  space_id        = "example"
  environment_id  = "test"
  content_type_id = "grouped"
  name            = "Grouped"
  description     = ""
  display_field   = "second"
  fields          = flatten(values({ for e in local.entries : "fields" => e.row... if e.keep }))
}

output "grouped_fields" {
  value = [for f in contentful_content_type.grouped.fields : [f.id, tostring(f.disabled)]]
}
