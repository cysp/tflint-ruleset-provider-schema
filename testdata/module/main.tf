terraform {
  required_providers {
    other = {
      source                = "example.org/vendor/other"
      configuration_aliases = [other.test]
    }
  }
}

variable "key" { type = string }
variable "wide" { default = { field = "used", surplus = "projected" } }
locals { wide = { field = "used", surplus = "projected" } }

resource "example_item" "main" {
  plain           = "anything"
  tags            = { arbitrary = "ok" }
  extra_top_level = true
  entries = [
    var.wide,
    "${local.wide}",
    { (var.key) = true, feild = var.key },
  ]
  group {
    inner {
      options = {
        (var.key) = [{ field = "ok", "other-key" = var.key }]
      }
    }
  }
}
resource "example_item" "selected" {
  provider = other.test
  entries  = [{ alternate = true }, { alternat = true, enabld = false, enabeld = true }]

  for_each = { instance = true }
  _ {
    for_each = { feild = true }
  }
}
resource "example_item" "override" {
  entries = [{ unused = true }]
  group {
    inner { options = { x = [{ unused = true }] } }
  }
}
data "example_item" "skip" {
  entries = [{ ignored = true }]
}
module "child" { source = "./child" }

resource "example_item" "shadowed" {
  group {
    inner {
      options = {
        repeated = [{ shadowed = true }]
        repeated = [{ field = "effective" }]
      }
    }
  }
}

variable "provider_source" {
  type    = string
  const   = true
  default = "example.org/vendor/other"
}

resource "example_item" "computed" {
  provider = chosen
  entries  = [{ field = "accepted by one installed provider" }]
}

resource "example_item" "malformed_override" {
  entries = [{ superseded = true }]
}

resource "example_setting" "computed" {
  provider = chosen
  config   = { enabld = true }
}

# With --chdir, Terraform runs in this module while TFLint evaluates path.cwd in the parent.
locals {
  directory_source = { module = "example.org/vendor/other" }[basename(path.cwd)]
}

resource "example_setting" "unresolved" {
  provider = directory
  config   = { enabld = true }
}

resource "example_item" "dynamic_override" {
  group {
    inner { options = { x = [{ feild = true }] } }
  }
}

locals {
  shared_entries = [{ obsolete = true }]
  entries_alias  = local.shared_entries
}

resource "example_item" "shared_collection" {
  entries = local.entries_alias
}

resource "example_item" "mixed_origins" {
  entries = [merge(local.wide, { extra = true })]
}

# Terraform distinguishes U+00E9 from U+0065 U+0301 in local identifiers.
locals {
  é = { composed = true }
  é = { decomposed = true }
}
