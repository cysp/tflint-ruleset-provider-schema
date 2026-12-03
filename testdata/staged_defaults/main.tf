variable "settings" {
  type = set(object({
    name    = string
    dropped = optional(bool, false)
    nested  = object({ dropped = bool })
    made    = optional(bool, true)
  }))
  default = [
    { name = "z", dropped = true, nested = { dropped = true } },
    { name = "a", nested = { dropped = false } },
    { name = "z", dropped = true, nested = { dropped = true } },
    { name = "a", dropped = false, nested = { dropped = false } },
  ]
}

output "settings" {
  value = { for item in var.settings : item.name => item }
}
