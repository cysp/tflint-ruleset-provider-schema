variable "inputs" {
  type    = map(string)
  default = { included = "[1]", excluded = "[]" }
}

variable "choice" {
  type      = string
  sensitive = true
  default   = "1"
}

resource "example_item" "decoded" {
  for_each = var.inputs
  entries  = [for item in jsondecode(each.value) : { decoded_extra = item }]
}

resource "example_item" "filtered" {
  for_each = var.inputs
  entries = [for text in [each.value] : {
    filtered_extra = { "1" = true, other = false }[var.choice]
  } if length(text) > 2]
}

resource "example_item" "protected_filter" {
  for_each = var.inputs
  entries  = [for text in [each.value] : { private_extra = true } if length(text) > 2 && can(tonumber(var.choice))]
}
