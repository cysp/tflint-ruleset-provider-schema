variable "pick" {
  type      = bool
  sensitive = true
  nullable  = false
}

output "flags" {
  type      = set(object({ disabled = optional(bool, false) }))
  sensitive = true
  value = [for r in [
    { keep = true, v = [{ disbaled = true }] },
    { keep = var.pick, v = [{ disabled = false }] },
    { keep = true, v = [] },
  ] : r.v[0] if r.keep]
}
