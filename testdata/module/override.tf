resource "example_item" "override" {
  entries = [{ field = "updated" }]
  group {}
}

terraform {
  required_providers {
    chosen    = { source = var.provider_source }
    directory = { source = local.directory_source }
  }
}

resource "example_item" "malformed_override" {
  entries = []
  group "unexpected" {}
}

resource "example_item" "dynamic_override" {
  dynamic "group" {
    for_each = []
    content {}
  }
}

locals {
  shared_entries = [merge({ field = var.key }, { extra = true })]
}
