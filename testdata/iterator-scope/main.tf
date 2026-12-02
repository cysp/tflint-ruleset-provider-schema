locals {
  value    = uuid()
  selector = startswith(uuid(), "a") ? "filed" : "other_extra"
  key      = local.selector
}

resource "example_item" "shadowed" {
  dynamic "group" {
    for_each = ["{\"chosen\":[{\"filed\":\"typo\"}]}"]
    iterator = local
    content {
      inner { options = jsondecode(local.value) }
    }
  }
}

resource "example_item" "module_dependency" {
  dynamic "group" {
    for_each = ["{\"chosen\":[{\"KEY\":\"typo\"}]}"]
    iterator = row
    content {
      inner { options = jsondecode(replace(row.value, "KEY", local.key)) }
    }
  }
}
