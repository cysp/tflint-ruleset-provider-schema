variable "row" {
  type = object({ id = string, disabled = optional(bool, false) })
}
output "row" { value = var.row }
