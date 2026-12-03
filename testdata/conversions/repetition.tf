module "primary_count" {
  source  = "./child"
  count   = 1
  options = { ommitted = count.index == 0 }
}

module "overridden_count" {
  source   = "./child"
  for_each = {}
  options  = {}
}

output "counts" {
  value = [module.primary_count[0].omitted, module.overridden_count[0].omitted]
}
