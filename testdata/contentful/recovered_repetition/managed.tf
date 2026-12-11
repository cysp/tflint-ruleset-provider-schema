resource "contentful_content_type" "counted" {
  count = length(local.ids)

  space_id        = "example"
  environment_id  = "test"
  content_type_id = "counted"
  name            = "Example"
  description     = ""
  display_field   = "anchor"
  fields          = [local.anchor, merge(local.base, local.bad)]
}

resource "contentful_content_type" "keyed" {
  for_each = local.keyed

  space_id        = "example"
  environment_id  = "test"
  content_type_id = "keyed"
  name            = "Example"
  description     = ""
  display_field   = "anchor"
  fields          = [local.anchor, merge(local.base, local.bad)]
}

resource "contentful_content_type" "prefix" {
  count = length(concat(["fixed"], local.ids))

  space_id        = "example"
  environment_id  = "test"
  content_type_id = "prefix"
  name            = "Example"
  description     = ""
  display_field   = "anchor"
  fields          = concat([local.anchor], [for f in [merge(local.base, local.bad)] : f if count.index == 0])
}

resource "contentful_content_type" "fixed" {
  for_each = merge({ fixed = true }, local.keyed)

  space_id        = "example"
  environment_id  = "test"
  content_type_id = "fixed"
  name            = "Example"
  description     = ""
  display_field   = "anchor"
  fields          = concat([local.anchor], [for f in [merge(local.base, local.bad)] : f if each.key == "fixed"])
}

resource "contentful_content_type" "always_bad" {
  for_each = try([{ m = "bad-first" }][var.q ? 0 : 0], { m = "bad-next" })

  space_id        = "example"
  environment_id  = "test"
  content_type_id = "always_bad"
  name            = "Example"
  description     = ""
  display_field   = "anchor"
  fields          = concat([local.anchor], [for f in [merge(local.base, startswith(each.value, "bad") ? local.bad : local.good)] : f if each.key != ""])
}

resource "contentful_content_type" "sometimes_bad" {
  for_each = try([{ m = "bad-first" }][var.q ? 0 : 0], { m = "ok-next" })

  space_id        = "example"
  environment_id  = "test"
  content_type_id = "sometimes_bad"
  name            = "Example"
  description     = ""
  display_field   = "anchor"
  fields          = concat([local.anchor], [for f in [merge(local.base, startswith(each.value, "bad") ? local.bad : local.good)] : f if each.key != ""])
}

output "managed" {
  value = [
    for instances in [
      contentful_content_type.counted,
      contentful_content_type.keyed,
      contentful_content_type.prefix,
      contentful_content_type.fixed,
      contentful_content_type.always_bad,
      contentful_content_type.sometimes_bad,
      contentful_content_type.suffix,
    ] : [for instance in instances : [instance.fields[length(instance.fields) - 1].id, instance.fields[length(instance.fields) - 1].disabled]]
  ]
}

resource "contentful_content_type" "suffix" {
  count = length(try([["fixed", "extra"]][var.q ? 0 : 0], ["fixed"]))

  space_id        = "example"
  environment_id  = "test"
  content_type_id = "suffix"
  name            = "Example"
  description     = ""
  display_field   = "anchor"
  fields          = concat([local.anchor], [for f in [merge(local.base, local.bad)] : f if count.index == 1])
}
