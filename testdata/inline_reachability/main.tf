variable "pick" {
  type      = bool
  sensitive = true
}

output "filters" {
  value = [
    for keep in ["true", "false"] : convert({ ommitted = true }, object({ omitted = optional(bool, false) })).omitted
    if keep
  ]
}

output "splats" {
  value = {
    empty    = [][*][convert({ indx = 1 }, object({ index = optional(number, 0) })).index]
    nullable = null[*][convert({ indx = 1 }, object({ index = optional(number, 0) })).index]
    tuple    = [[false, true]][*][convert({ indx = 1 }, object({ index = optional(number, 0) })).index]
    object   = { a = false, b = true }[*][convert({ selectd = "b" }, object({ selected = optional(string, "a") })).selected]
  }
}

output "protected" {
  sensitive = true
  value = {
    splat  = (var.pick ? [[false, true]] : [])[*][convert({ indx = 1 }, object({ index = optional(number, 0) })).index]
    filter = [for keep in [var.pick] : convert({ ommitted = true }, object({ omitted = optional(bool, false) })).omitted if keep]
  }
}

output "sibling" {
  sensitive = true
  value = [
    for item in [{ keep = true, unknown = uuid(), hidden = [{ a = 0 }, { b = 0 }][var.pick ? 0 : 1] }] :
    convert({ ommitted = true }, object({ omitted = optional(bool, false) })).omitted if item.keep
  ]
}
