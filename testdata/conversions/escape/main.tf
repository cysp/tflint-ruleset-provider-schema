resource "terraform_data" "escaped" {
  for_each = { first = { omitted = true }, second = { ommitted = true } }
  _ {
    input = convert(each.value, object({ omitted = optional(bool, false) }))
  }
}

output "instances" {
  value = { for key, item in terraform_data.escaped : key => item.input.omitted }
}
