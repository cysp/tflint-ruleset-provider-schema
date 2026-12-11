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
  value = [module.escaped.omitted, module.direct.omitted, module.native.omitted, module.overridden.omitted]
}
