locals {
  keep    = "filed"
  discard = "field"
}

resource "example_item" "generated_bindings" {
  for_each = merge({ later = { keep = "field", discard = "field", extra = uuid() } }, {
    for local in [{ keep = "field", discard = "filed" }] : "now" => {
      keep    = local.keep
      discard = local.discard
    }
  })
  entries = [
    { (each.value.keep) = "kept" },
    { (each.value.discard) = "discarded" },
  ]
}
