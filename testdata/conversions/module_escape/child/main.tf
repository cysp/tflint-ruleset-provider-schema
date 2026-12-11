variable "dynamic" { type = any }
output "omitted" { value = var.dynamic.omitted }

variable "options" {
  type    = object({ omitted = optional(bool, false) })
  default = {}
}
output "options_omitted" { value = var.options.omitted }
