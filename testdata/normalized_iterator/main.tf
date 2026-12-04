variable "hidden_key" {
  type      = string
  sensitive = true
}

locals {
  flags = { title = { disabled = false }, status = { disbaled = true } }
}

output "flags" {
  value = {
    constructed = [for key in ["DISBALED"] : convert({ (lower(key)) = true }, object({ disabled = optional(bool, false) })).disabled]
    indexed     = [for key in ["TITLE", "STATUS"] : convert(local.flags[lower(key)], object({ disabled = optional(bool, false) })).disabled]
    lookup      = [for key in ["ABSENT", "STATUS"] : convert(lookup(local.flags, lower(key), {}), object({ disabled = optional(bool, false) })).disabled]
    hoisted     = [for key in [for raw in ["DISBALED"] : lower(raw)] : convert({ (key) = true }, object({ disabled = optional(bool, false) })).disabled]
    shadowed    = [for key in ["TITLE"] : [for key in ["STATUS"] : convert(local.flags[core::lower(key)], object({ disabled = optional(bool, false) })).disabled]]
    filtered    = [for key in ["STATUS"] : convert(local.flags[lower(key)], object({ disabled = optional(bool, false) })).disabled if key == "TITLE"]
    nullable    = [for key in ["STATUS"] : convert(lookup(local.flags, lower(key), null), object({ disabled = optional(bool, false) })).disabled]
    no_default  = [for key in ["STATUS"] : convert(lookup(local.flags, lower(key)), object({ disabled = optional(bool, false) })).disabled]
    map_default = [for key in ["STATUS"] : can(convert(lookup(local.map_flags, lower(key), true), object({ disabled = optional(bool, false) })))]
    failed      = [for key in ["ABSENT"] : try(convert(local.flags[lower(key)], object({ disabled = optional(bool, false) })).disabled, false)]
  }
}

output "protected" {
  sensitive = true
  value     = [for key in [var.hidden_key] : convert(lookup(local.flags, lower(key), {}), object({ disabled = optional(bool, false) })).disabled]
}

variable "public_key" { type = string }

output "selection" {
  value = [for key in [var.public_key] : convert(local.flags[lower(key)], object({ disabled = optional(bool, false) })).disabled]
}

locals { map_flags = tomap({ status = local.flags.status }) }

variable "pick" {
  type      = bool
  nullable  = false
  sensitive = true
}

locals {
  safe = var.pick ? local.flags.status : local.flags.title
}

output "acceptance" {
  sensitive = true
  value = {
    default = [for k in ["STATUS"] : can(convert(lookup(local.flags, lower(k), var.pick ? local.flags["missing"] : local.flags.title), object({ disabled = optional(bool, false) })))]
    sibling = [for k in ["STATUS"] : can(convert(({ status = local.flags.status, other = var.pick ? local.flags["missing"] : local.flags.title })[lower(k)], object({ disabled = optional(bool, false) })))]
    safe    = [for k in ["STATUS"] : can(convert(lookup(local.flags, lower(k), local.safe), object({ disabled = optional(bool, false) })))]
  }
}

variable "text" {
  type      = string
  sensitive = true
}

output "default_conversion" {
  sensitive = true
  value     = [for key in ["STATUS"] : can(convert(lookup(local.map_flags, lower(key), { disbaled = var.text }), object({ disabled = optional(bool, false) })))]
}

output "trimmed" {
  type = object({ disabled = optional(bool, false), note = string })
  value = one([for k in [" disbaled "] : convert(
    { (trimspace(k)) = true, note = "literal" }, object({ disabled = optional(bool, false), note = string })
  )])
}

output "trimmed_control" {
  value = one([for k in [trimspace(" disbaled ")] : convert(
    { (k) = true, note = "literal" }, object({ disabled = optional(bool, false), note = string })
  )])
}

output "trimmed_protected" {
  sensitive = true
  value     = one([for k in [var.hidden_key] : convert(lookup(local.flags, lower(core::trimspace(k)), {}), object({ disabled = optional(bool, false) })).disabled])
}

output "formatted" {
  value = one([for k in ["disba"] : convert(
    { (format("%sled", k)) = true }, object({ disabled = optional(bool, false) })
  ).disabled])
}

output "formatted_control" {
  value = one([for k in [format("%sled", "disba")] : convert(
    { (k) = true }, object({ disabled = optional(bool, false) })
  ).disabled])
}

locals {
  initial_cluster = format("%.1s", "क्ष")
  upper_mapping   = upper("ᲊ")
  lower_mapping   = lower("Ᲊ")
}

output "unicode_keys" {
  value = {
    width = [for k in ["क्ष"] : convert({ (format("%.1s", k) == local.initial_cluster ? "disabled" : "disbaled") = true }, object({ disabled = optional(bool, false) })).disabled]
    slice = [for k in ["क्ष"] : convert({ (substr(k, 0, 1) == local.initial_cluster ? "disabled" : "disbaled") = true }, object({ disabled = optional(bool, false) })).disabled]
    lower = [for k in ["Ᲊ"] : convert({ (lower(k) == local.lower_mapping ? "disabled" : "disbaled") = true }, object({ disabled = optional(bool, false) })).disabled]
    upper = [for k in ["ᲊ"] : convert({ (upper(k) == local.upper_mapping ? "disabled" : "disbaled") = true }, object({ disabled = optional(bool, false) })).disabled]
  }
}
