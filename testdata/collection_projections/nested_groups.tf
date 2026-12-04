output "wrapped_groups" {
  type  = list(object({ id = string, disabled = optional(bool, false) }))
  value = flatten([[values(local.grouped)]])
}

output "wrapped_first" {
  type  = object({ id = string, disabled = optional(bool, false) })
  value = flatten([[values(local.grouped)]])[0]
}

output "wrapped_optional" {
  sensitive = true
  type      = list(object({ id = string, disabled = optional(bool, false) }))
  value     = flatten([[values({ for r in local.optional : "section" => r.row... if r.keep })]])
}
