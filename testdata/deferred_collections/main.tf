locals {
  nonce    = uuid()
  choose   = contains(["0", "1", "2", "3", "4", "5", "6", "7"], substr(local.nonce, 0, 1))
  left     = toset(local.choose ? ["keep", "optional"] : ["keep"])
  right    = toset(local.choose ? ["keep"] : ["keep", "optional"])
  bad      = { disbaled = true }
  fixed    = { ommitted = true }
  shared   = [for k in setintersection(local.left, local.right) : local.bad]
  optional = [for k in setsubtract(local.left, local.right) : local.bad]
  rest     = [for k in setsubtract(local.left, local.right) : { disabled = false }]
}
output "common" {
  type  = list(object({ disabled = optional(bool, false) }))
  value = local.shared
}
output "optional" {
  type  = list(object({ disabled = optional(bool, false) }))
  value = local.optional
}
output "wide" {
  type  = object({ fixed = object({ omitted = optional(bool, false) }), rest = list(object({ disabled = optional(bool, false) })) })
  value = { fixed = local.fixed, rest = local.rest }
}
output "direct" {
  type  = list(object({ disabled = optional(bool, false) }))
  value = [local.bad]
}
output "explicit" {
  value = convert(local.shared, list(object({ disabled = optional(bool, false) })))
}
output "staged" {
  value = { fixed = convert(local.fixed, object({ omitted = optional(bool, false) })), rest = local.rest }
}

variable "hidden" {
  type      = bool
  default   = false
  sensitive = true
  nullable  = false
}
output "private" {
  sensitive = true
  type      = list(object({ disabled = optional(bool, false) }))
  value     = [for k in setsubtract(local.left, toset(var.hidden ? ["optional"] : ["keep", "optional"])) : local.bad]
}
output "invalid" {
  value = can(convert({ fixed = local.fixed, text = substr(local.nonce, 0.5, 1) }, object({ fixed = object({ omitted = optional(bool, false) }), text = string })))
}
output "invalid_collection" {
  value = can(convert({ fixed = local.fixed, selected = contains({ key = "value" }, local.nonce) }, object({ fixed = object({ omitted = optional(bool, false) }), selected = bool })))
}
output "deferred_keys" {
  type  = object({ allowed = optional(bool, false) })
  value = { (timestamp()) = true, (bcrypt("placeholder", 4)) = true }
}
