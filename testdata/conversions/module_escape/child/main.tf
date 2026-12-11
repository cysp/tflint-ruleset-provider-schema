variable "dynamic" { type = any }
output "omitted" { value = var.dynamic.omitted }
