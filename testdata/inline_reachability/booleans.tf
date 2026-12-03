resource "terraform_data" "pending" {}

output "boolean_guards" {
  sensitive = true
  value = {
    off_and = false && convert({ indx = true }, object({ index = optional(bool, false) })).index
    off_or  = true || convert({ indx = true }, object({ index = optional(bool, false) })).index
    off_if  = false ? convert({ indx = true }, object({ index = optional(bool, false) })).index : false
    on_and  = true && convert({ indx = true }, object({ index = optional(bool, false) })).index
    on_or   = false || convert({ indx = true }, object({ index = optional(bool, false) })).index
    on_if   = true ? convert({ indx = true }, object({ index = optional(bool, false) })).index : false
    private = var.pick && convert({ indx = true }, object({ index = optional(bool, false) })).index
    nested  = (false && convert({ indx = true }, object({ index = optional(bool, false) })).index) || convert({ indx = true }, object({ index = optional(bool, false) })).index
    left    = convert({ indx = true }, object({ index = optional(bool, false) })).index && false
  }
}

output "pending_guard" {
  value = (terraform_data.pending.id != "") && convert({ indx = true }, object({ index = optional(bool, false) })).index
}
