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
