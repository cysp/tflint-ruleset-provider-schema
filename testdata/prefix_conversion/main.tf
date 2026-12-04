variable "text" {
  type      = string
  sensitive = true
  nullable  = false
}

variable "pick" {
  type      = bool
  sensitive = true
  nullable  = false
}

locals {
  field    = { disbaled = true }
  optional = var.pick ? [{}] : []
  checked  = reverse([merge(local.field, { disabled = var.text })])
  sibling  = reverse([merge(local.field, { label = var.text })])
}

output "converted" {
  sensitive = true
  value = can(convert(concat(local.checked, local.optional)[0],
  object({ disabled = bool })))
}

output "public" {
  sensitive = true
  value = convert(concat(local.sibling, local.optional)[0],
  object({ disabled = optional(bool, false), label = string })).disabled
}

output "filtered" {
  sensitive = true
  value = can(convert([for row in [
    { keep = true, field = local.checked[0] },
    { keep = var.pick, field = {} },
  ] : row.field if row.keep][0], object({ disabled = bool })))
}
