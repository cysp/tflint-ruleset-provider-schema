variable "key" {
  type    = string
  default = "1"
}

locals {
  choices = { "1" = "first_choice", other = "second_choice" }
}

resource "example_item" "module_shadow" {
  entries = [for var in [{ key = var.selector }] : { (local.choices[var.key]) = true }]
}

resource "example_item" "instance_shadow" {
  for_each = { "1" = true }
  entries  = [for each in [{ key = var.selector }] : { (local.choices[each.key]) = true }]
}
