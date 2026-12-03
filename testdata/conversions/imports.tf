resource "terraform_data" "existing" {
  count = 1
}

import {
  for_each = [{ id = "00000000-0000-0000-0000-000000000001", ommitted = true }]
  to       = terraform_data.existing[each.key]
  id       = convert(each.value, object({ id = string, omitted = optional(bool) })).id
}

resource "terraform_data" "absent" {
  count = 0
}

import {
  for_each = []
  to       = terraform_data.absent[each.key]
  id       = convert({ unreachable = true, id = "absent" }, object({ id = string })).id
}
