module "counted" {
  source = "./child"
  count  = length(local.ids)

  row = local.bad
}

module "keyed" {
  source   = "./child"
  for_each = local.keyed

  row = local.bad
}

module "prefix" {
  source = "./child"
  count  = length(concat(["fixed"], local.ids))

  row = count.index == 0 ? local.bad : local.placeholder
}

module "fixed" {
  source   = "./child"
  for_each = merge({ fixed = true }, local.keyed)

  row = each.key == "fixed" ? local.bad : local.placeholder
}

module "always_bad" {
  source   = "./child"
  for_each = try([{ m = "bad-first" }][var.q ? 0 : 0], { m = "bad-next" })

  row = startswith(each.value, "bad") ? local.bad : local.good
}

module "sometimes_bad" {
  source   = "./child"
  for_each = try([{ m = "bad-first" }][var.q ? 0 : 0], { m = "ok-next" })

  row = startswith(each.value, "bad") ? local.bad : local.good
}

output "declared" {
  value = [
    for instances in [
      module.counted,
      module.keyed,
      module.prefix,
      module.fixed,
      module.always_bad,
      module.sometimes_bad,
      module.suffix,
    ] : [for instance in instances : [instance.row.id, instance.row.disabled]]
  ]
}

module "suffix" {
  source = "./child"
  count  = try([2][var.q ? 0 : 0], 1)

  row = count.index == 1 ? local.bad : local.placeholder
}

module "string_suffix" {
  source = "./child"
  count  = length(try(["ab"][var.q ? 0 : 0], "🇦🇺"))

  row = count.index == 1 ? local.bad : local.placeholder
}

output "string_suffix" {
  value = [for instance in module.string_suffix : [instance.row.id, instance.row.disabled]]
}
