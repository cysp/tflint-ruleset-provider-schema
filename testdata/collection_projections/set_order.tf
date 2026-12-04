locals {
  unordered_rows = toset([
    { a = "m", field = local.bad },
    { a = var.pick ? "a" : "z", field = local.good },
  ])
  unordered_groups = { for r in local.unordered_rows : "all" => r.field... }
}

output "set_fields" {
  type  = list(object({ id = string, disabled = optional(bool, false) }))
  value = flatten(values(local.unordered_groups))
}

output "set_first" {
  type  = object({ id = string, disabled = optional(bool, false) })
  value = flatten(values(local.unordered_groups))[0]
}
