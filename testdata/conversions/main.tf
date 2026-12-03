variable "options" {
  type    = object({ omitted = optional(bool, false) })
  default = { ommitted = true }
}

variable "nested" {
  type = object({
    options = optional(tuple([object({ omitted = optional(bool, false) })]), [{ ommitted = true }])
  })
  default = {}
}

variable "assigned" {
  type    = map(list(object({ omitted = optional(bool, false) })))
  default = {}
}

variable "flags" {
  type    = map(bool)
  default = { arbitrary = true }
}

variable "optional_missing" {
  type    = object({ omitted = optional(bool, false) })
  default = {}
}

output "typed" {
  type  = set(object({ omitted = optional(bool, false) }))
  value = [{ ommitted = true }]
}

output "results" {
  value = {
    variable = var.options.omitted
    optional = var.nested.options[0].omitted
    assigned = var.assigned["free"][0].omitted
    missing  = var.optional_missing.omitted
    map_key  = var.flags.arbitrary
  }
}
