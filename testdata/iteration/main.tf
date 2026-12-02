resource "example_item" "iterated_groups" {
  for_each = { field = "[{\"iterator_extra\":true}]", phantom_extra = "[]" }

  dynamic "group" {
    for_each = jsondecode(each.value)
    iterator = record
    content {
      inner { options = { selected = [merge({ (each.key) = "keep" }, record.value)] } }
    }
  }
}
