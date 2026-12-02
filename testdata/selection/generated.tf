resource "example_item" "filtered_keys" {
  entries = [for id in ["excluded", "filed"] : merge({}, {
    (id) = { "1" = true, other = false }[var.selector]
  }) if id != "excluded"]
}

resource "example_item" "record" {
  for_each = {
    only = {
      header = { filed = true }
      title  = { "1" = "numeric_title", other = "other_title" }[var.selector]
      run_id = uuid()
    }
  }
  entries = [each.value.header, { (each.value.title) = true }]
}
