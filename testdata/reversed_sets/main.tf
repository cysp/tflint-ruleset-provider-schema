variable "q" { type = bool }
variable "s" {
  type     = string
  nullable = false
}
variable "private" {
  type      = string
  sensitive = true
  nullable  = false
}
locals {
  bad      = { id = "m", disbaled = true }
  good     = { id = "healthy", disabled = true }
  base     = toset(["m", var.s])
  choice   = try([local.base][var.q ? 0 : 0], toset(["m", "zz"]))
  keys     = reverse(local.base)
  chosen   = reverse(local.choice)
  expanded = reverse([local.choice]...)
  private  = { a = "a", z = "z" }[var.private]
}
output "direct" {
  type  = object({ id = string, disabled = optional(bool, false) })
  value = try(local.keys[1] == "m", false) ? local.bad : local.good
}
output "choice" {
  type  = object({ id = string, disabled = optional(bool, false) })
  value = try(local.chosen[1] == "m", false) ? local.bad : local.good
}
output "nested" {
  type  = object({ id = string, disabled = optional(bool, false) })
  value = try(contains([local.expanded[1]], "m"), false) ? local.bad : local.good
}
output "rows" {
  type  = list(object({ id = string, disabled = optional(bool, false) }))
  value = [for i, name in local.chosen : name == "m" ? local.bad : local.good if i == 1]
}
output "member" {
  type  = object({ id = string, disabled = optional(bool, false) })
  value = contains(local.keys, "m") ? local.bad : local.good
}
output "length" {
  type  = object({ id = string, disabled = optional(bool, false) })
  value = length(local.keys) > 0 ? local.bad : local.good
}
output "two" {
  type  = object({ id = string, disabled = optional(bool, false) })
  value = length(local.keys) == 2 ? local.bad : local.good
}
output "caught" {
  type  = object({ id = string, disabled = optional(bool, false) })
  value = try([contains(local.keys, "m")][var.q ? 0 : 0], false) ? local.bad : local.good
}
output "private" {
  sensitive = true
  type      = object({ id = string, disabled = optional(bool, false) })
  value     = reverse(toset(["m", local.private]))[1] == "m" ? local.bad : local.good
}

locals {
  recovered_set = toset([try(["m"][var.q ? 0 : 0], "z"), var.s])
}

output "recovered_member" {
  type  = object({ id = string, disabled = optional(bool, false) })
  value = contains(local.recovered_set, "m") ? local.bad : local.good
}

output "recovered_reverse_member" {
  type  = object({ id = string, disabled = optional(bool, false) })
  value = contains(reverse(local.recovered_set), "m") ? local.bad : local.good
}

output "recovered_length" {
  type  = object({ id = string, disabled = optional(bool, false) })
  value = length(reverse(local.recovered_set)) > 0 ? local.bad : local.good
}
