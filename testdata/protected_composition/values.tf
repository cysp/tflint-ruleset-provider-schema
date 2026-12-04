locals {
  ranked = [
    { key = "z", keep = true, row = local.required[1] },
    { key = "a", keep = var.pick, row = local.required[0] },
  ]
  ranked_values = values({ for item in local.ranked : item.key => item.row if item.keep })
}

output "ranked_values" {
  type      = list(object({ disabled = optional(bool, false) }))
  sensitive = true
  value     = local.ranked_values
}

output "ranked_first" {
  type      = object({ disabled = optional(bool, false) })
  sensitive = true
  value     = local.ranked_values[0]
}

output "distinct_keys" {
  sensitive = true
  value = can(convert(values({
    for item in local.ranked : "same" => item.row if item.keep
  }), list(object({ disabled = optional(bool, false) }))))
}

output "valid_rows" {
  sensitive = true
  value = can(convert(values({
    for item in local.ranked : item.key => merge(item.row, {
      flag = item.key == "a" ? "invalid" : "true"
    }) if item.keep
  }), list(object({ disabled = optional(bool, false), flag = bool }))))
}

output "reverse_first" {
  type      = object({ disabled = optional(bool, false) })
  sensitive = true
  value     = reverse(local.ranked_values)[0]
}

output "reverse_shifted" {
  type      = object({ disabled = optional(bool, false) })
  sensitive = true
  value     = reverse(reverse(local.ranked_values))[0]
}

output "one_optional" {
  sensitive = true
  value     = can(convert(one(local.ranked_values), object({ disabled = optional(bool, false) })))
}

output "reverse_invalid" {
  sensitive = true
  value = can(convert(reverse(values({
    for item in local.ranked : item.key => merge(item.row, {
      flag = item.key == "a" ? "invalid" : "true"
    }) if item.keep
  })), list(object({ disabled = optional(bool, false), flag = bool }))))
}
