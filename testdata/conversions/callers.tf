variable "models" {
  default = { article = { ommitted = true }, author = { omitted = true } }
}

module "from_value" {
  source   = "./child"
  for_each = var.models
  options  = each.value
}

module "from_index" {
  source   = "./child"
  for_each = var.models
  options  = var.models[each.key]
}

module "from_merge" {
  source   = "./child"
  for_each = var.models
  options  = merge({}, each.value)
}

module "projection" {
  source = "./child"
  # tflint-ignore: provider_schema_discarded_typed_object_attribute
  options = { tracking_label = true }
}

output "callers" {
  value = [
    [for instance in module.from_value : instance.omitted],
    [for instance in module.from_index : instance.omitted],
    [for instance in module.from_merge : instance.omitted],
    [for instance in module.decoded : instance.omitted],
  ]
}
