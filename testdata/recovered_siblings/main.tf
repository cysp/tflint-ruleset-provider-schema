variable "q" { type = bool }

locals {
  first = { id = "keep-unstable", disabled = true, ommitted = true }
  other = { id = "skip", disabled = true, omitted = true }
  fixed = { id = "keep-fixed", disbaled = true, omitted = true }
  row   = try([local.first][var.q ? 0 : 0], local.other)
  rows  = [local.row, local.fixed]
}
output "filtered" {
  type  = list(object({ id = string, disabled = optional(bool, false), omitted = optional(bool, false) }))
  value = [for row in local.rows : row if startswith(row.id, "keep")]
}
output "subset" {
  type  = list(object({ id = string, disabled = optional(bool, false), omitted = optional(bool, false) }))
  value = [for row in local.rows : row if sha256(row.id) == sha256("keep-fixed")]
}
output "by_name" {
  type  = object({ id = string, disabled = optional(bool, false), omitted = optional(bool, false) })
  value = { for row in [local.row] : "x" => row }.x
}
output "group" {
  type  = object({ id = string, disabled = optional(bool, false), omitted = optional(bool, false) })
  value = one({ for row in [local.row] : "x" => row... }.x)
}
output "stable_group" {
  type  = object({ id = string, disabled = optional(bool, false), omitted = optional(bool, false) })
  value = one({ for row in local.rows : row.id => row... }["keep-fixed"])
}
output "first_list" {
  type  = object({ id = string, disabled = optional(bool, false), omitted = optional(bool, false) })
  value = one(coalescelist([local.row], [local.fixed]))
}
output "filtered_group" {
  type  = list(object({ id = string, disabled = optional(bool, false), omitted = optional(bool, false) }))
  value = { for row in local.rows : "one" => row... if startswith(row.id, "keep") }.one
}
output "filtered_map" {
  type  = list(object({ id = string, disabled = optional(bool, false), omitted = optional(bool, false) }))
  value = values({ for row in local.rows : row.id => row if startswith(row.id, "keep") })
}
output "ambiguous" {
  type  = list(object({ disabled = optional(bool, false) }))
  value = [for row in [local.row, { id = "skip-fixed" }] : { disbaled = true } if startswith(row.id, "keep")]
}
locals {
  required_tail = try([[local.other, local.fixed]][var.q ? 0 : 0], [local.fixed])
  changing_tail = try([[local.other, local.fixed]][var.q ? 0 : 0], [local.other])
}
output "tail" {
  type  = object({ id = string, disabled = optional(bool, false), omitted = optional(bool, false) })
  value = reverse(local.required_tail)[0]
}
output "changing_tail" {
  type  = object({ id = string, disabled = optional(bool, false), omitted = optional(bool, false) })
  value = reverse(local.changing_tail)[0]
}
output "complete_required" {
  type  = list(object({ id = string, disabled = optional(bool, false), omitted = optional(bool, false) }))
  value = local.required_tail
}
output "complete_optional" {
  type  = list(object({ id = string, disabled = optional(bool, false), omitted = optional(bool, false) }))
  value = local.changing_tail
}
