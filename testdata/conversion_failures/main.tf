variable "items" { type = list(bool) }

resource "terraform_data" "pending" {}

output "source" {
  type  = object({ declared = bool })
  value = try({ extra = true, declared = var.items[0] }, { declared = false })
}

output "host_unknown" {
  type  = object({ declared = number })
  value = { extra = uuid(), declared = length(terraform_data.pending.id) }
}
