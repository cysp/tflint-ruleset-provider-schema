variable "audience" { type = string }
variable "unknown_count" { type = number }
variable "unknown_flag" { type = bool }
variable "generated_key" { type = string }
variable "sensitive_key" {
  sensitive = true
  default   = "protected_name"
}
variable "ephemeral_key" {
  ephemeral = true
  default   = "ephemeral_name"
}

locals {
  delivery = {
    internal = { field = "keep", selection_extra = "discard" }
    public   = { field = "keep" }
  }
  common = {
    first  = { common_extra = "first", first_only = "first" }
    second = { common_extra = "second", second_only = "second" }
  }
  generated = [for value in ["a", "b"] : { (var.generated_key) = value }]
}

resource "example_item" "selection" {
  entries = [
    local.delivery["internal"],
    [local.delivery.public, local.delivery.internal][1],
    merge(local.delivery, {}).internal,
    local.delivery[var.audience],
    local.common[var.audience],
    var.unknown_flag ? tomap(local.common.first) : tomap(local.common.second),
    var.unknown_flag ? tomap(local.delivery.public) : tomap(local.delivery.internal),
    true ? local.delivery.public : local.delivery.internal,
    # tflint-ignore: provider_schema_discarded_object_attribute
    local.delivery["internal"],
  ]
}

resource "example_item" "generated" {
  entries = local.generated
}

resource "example_item" "decoded" {
  entries = jsondecode("[{\"decoded_extra\":true}]")
}

resource "example_item" "protected" {
  entries = [
    { (var.sensitive_key) = true },
    { (var.ephemeral_key) = true },
    { public_name = var.sensitive_key },
  ]
}

resource "example_item" "repeated" {
  for_each = { a = local.delivery.internal, b = local.delivery.public, c = local.delivery.internal }
  entries  = [each.value]
}

resource "example_item" "counted" {
  count   = 2
  entries = [local.delivery[["public", "internal"][count.index]]]
}

resource "example_item" "zero_count" {
  count   = 0
  entries = [{ never_created = true }]
}

resource "example_item" "empty_for_each" {
  for_each = {}
  entries  = [{ never_created = true }]
}

resource "example_item" "unknown_count" {
  count   = var.unknown_count
  entries = [{ might_never_exist = true }]
}

resource "example_item" "generated_group" {
  dynamic "group" {
    for_each = { a = [{ generated_block_extra = "discard" }] }
    iterator = selected
    content {
      inner { options = { generated = selected.value } }
    }
  }
}

resource "example_legacy" "legacy_blocks" {
  settings {
    options = [{ field = "keep", legacy_block_extra = "discard" }]
  }
}

resource "example_item" "decoded_instances" {
  for_each = { clean = "[]", typo = "[{\"instance_extra\":true}]" }
  entries  = jsondecode(each.value)
}

resource "example_item" "enabled_by_override" {
  count   = 0
  entries = [local.delivery[["public", "internal"][count.index]]]
}

resource "example_item" "disabled_by_override" {
  count   = 2
  entries = [{ never_created = true }]
}

locals {
  protected_choice = {
    protected_name = { public_common = true, private_choice = true }
    alternative    = { public_common = true, alternative_choice = true }
  }[var.sensitive_key]
}

resource "example_item" "protected_selection" {
  entries = [local.protected_choice]
}

locals {
  audiences = {
    protected_name = { selected_private_key = true }
    alternative    = { another_private_key = true }
  }
}

resource "example_item" "protected_iteration" {
  for_each = local.audiences[var.sensitive_key]
  entries  = [{ (each.key) = true, public_iteration = true }]
}

resource "example_item" "protected_dynamic" {
  dynamic "group" {
    for_each = local.audiences[var.sensitive_key]
    content {
      inner { options = { item = [{ (group.key) = true, public_dynamic = true }] } }
    }
  }
}

locals {
  sample = uuid()
  choice = startswith(local.sample, "a")
}

resource "example_item" "deferred_choices" {
  entries = [
    local.choice ? tomap({ first_only = true }) : tomap({ second_only = true }),
    local.choice ? tomap({ shared = true, first_only = true }) : tomap({ shared = true, second_only = true }),
  ]
}

resource "example_item" "deferred_instance" {
  count   = local.choice ? 1 : 0
  entries = [{ only_if_created = true }]
}

resource "example_item" "protected_generated_key" {
  entries = [for id in ["title", "subtitle"] : { (var.sensitive_key) = id }]
}

resource "example_item" "empty_comprehension" {
  entries = [for id in [] : { empty_extra = id }]
}

locals {
  generated_records = [for id in ["one", "two"] : {
    public_extra = { protected_name = true, alternate = false }[var.sensitive_key]
  }]
}

resource "example_item" "shared_comprehension" {
  entries = local.generated_records
}

resource "example_item" "protected_iterator" {
  for_each = {
    record = can(tonumber(var.sensitive_key)) ? "[{\"numeric_only\": true}]" : "[{\"other_only\": true}]"
  }
  entries = jsondecode(each.value)
}

variable "copies" {
  type      = number
  sensitive = true
  default   = 2
}

resource "example_item" "sensitive_count" {
  count   = var.copies
  entries = [{ ("copy_${count.index}") = true }]
}

resource "example_item" "empty_sensitive_count" {
  count   = sensitive(0)
  entries = [{ never_created = true }]
}

resource "example_item" "common_deferred" {
  entries = [uuid() == "a" ? { field = "a", common_extra = true } : { field = "b", common_extra = false }]
}
