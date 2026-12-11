module "native" {
  source = "./child"
  _ {
    dynamic = convert({ ommitted = true }, object({ omitted = optional(bool, false) }))
  }
}

module "overridden" {
  source = "./child"
  _ {
    dynamic = convert({ superseded = true }, object({ omitted = optional(bool, false) }))
  }
}

output "values" {
  value = [module.escaped.omitted, module.direct.omitted, module.native.omitted, module.overridden.omitted, module.expanded["key"].options_omitted]
}

module "expanded" {
  source   = "./child"
  for_each = { key = jsonencode({ ommitted = true }) }
  dynamic  = { omitted = false }
  options  = jsondecode(each.value)
}

module "unused" {
  source  = "./child"
  count   = 1
  dynamic = {}
  _ { options = [{}][count.index] }
}
