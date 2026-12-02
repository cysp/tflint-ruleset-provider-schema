variable "selector" {
  type      = string
  sensitive = true
}

locals {
  numeric = can(tonumber(var.selector))
}

resource "example_item" "selection" {
  entries = [
    local.numeric ? tomap({ shared = true, numeric_only = true }) : tomap({ shared = true, other_only = true })
  ]
}

resource "example_item" "counted" {
  count   = local.numeric ? 1 : 0
  entries = [{ count_only = true }]
}
