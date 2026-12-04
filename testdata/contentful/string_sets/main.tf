terraform {
  required_providers {
    contentful = {
      source  = "cysp/contentful"
      version = "~> 0.3.1"
    }
  }
}
provider "contentful" { access_token = "placeholder" }

variable "pick" {
  type     = bool
  nullable = false
}
variable "hidden" {
  type      = bool
  sensitive = true
  nullable  = false
}

locals {
  field    = { name = "Field", type = "Symbol", required = false, localized = false }
  required = merge(local.field, { id = "m", disbaled = true })
  optional = merge(local.field, { id = "a", ommitted = true })
  excluded = merge(local.field, { id = "x", excluded = true })
  safe     = merge(local.field, { id = "safe" })
  table    = { m = local.required, a = local.optional, x = local.excluded }

  maybe             = var.pick ? ["a", "m"] : ["m"]
  members           = toset(concat(["m", "m", "x"], local.maybe))
  union             = setunion(toset(["m", "m"]), toset(local.maybe))
  intersection      = setintersection(local.members, toset(["m", "a"]))
  subtraction       = setsubtract(toset(["m", "m", "a", "x"]), toset(var.pick ? ["x"] : ["a", "x"]))
  union_rows        = [for id in sort(tolist(local.union)) : local.table[id]]
  intersection_rows = [for id in sort(tolist(local.intersection)) : local.table[id]]
  subtraction_rows  = [for id in sort(tolist(local.subtraction)) : local.table[id]]
}

resource "contentful_content_type" "union" {
  space_id        = "example"
  environment_id  = "test"
  content_type_id = "union"
  name            = "union"
  description     = ""
  display_field   = "m"
  fields          = local.union_rows
}

output "union" {
  type  = list(object({ id = string, name = string, type = string, required = bool, localized = bool, disabled = optional(bool, false), omitted = optional(bool, false) }))
  value = local.union_rows
}

resource "contentful_content_type" "intersection" {
  space_id        = "example"
  environment_id  = "test"
  content_type_id = "intersection"
  name            = "intersection"
  description     = ""
  display_field   = "m"
  fields          = local.intersection_rows
}

output "intersection" {
  type  = list(object({ id = string, name = string, type = string, required = bool, localized = bool, disabled = optional(bool, false), omitted = optional(bool, false) }))
  value = local.intersection_rows
}

resource "contentful_content_type" "subtraction" {
  space_id        = "example"
  environment_id  = "test"
  content_type_id = "subtraction"
  name            = "subtraction"
  description     = ""
  display_field   = "m"
  fields          = local.subtraction_rows
}

output "subtraction" {
  type  = list(object({ id = string, name = string, type = string, required = bool, localized = bool, disabled = optional(bool, false), omitted = optional(bool, false) }))
  value = local.subtraction_rows
}

output "first" {
  type  = object({ id = string, name = string, type = string, required = bool, localized = bool, disabled = optional(bool, false), omitted = optional(bool, false) })
  value = local.table[sort(tolist(local.union))[0]]
}

output "direct" {
  type  = object({ id = string, name = string, type = string, required = bool, localized = bool, disabled = optional(bool, false), omitted = optional(bool, false) })
  value = local.table["m"]
}

output "protected" {
  sensitive = true
  type      = list(object({ id = string, name = string, type = string, required = bool, localized = bool, disabled = optional(bool, false), omitted = optional(bool, false) }))
  value = [for id in sort(tolist(setsubtract(toset(["m", "safe"]), toset(var.hidden ? ["m"] : [])))) :
    { m = local.required, safe = local.safe }[id]
  ]
}

output "coerced" {
  type = list(object({ id = string, name = string, type = string, required = bool, localized = bool, disabled = optional(bool, false), omitted = optional(bool, false) }))
  value = [for id in sort(tolist(setsubtract(toset(concat([1, "safe"], var.pick ? ["1"] : [])), toset(["1"])))) :
    { "1" = local.required, safe = local.safe }[id]
  ]
}

output "caught" {
  value = {
    null_set = can(convert([for id in sort(tolist(setunion(toset(["m"]), var.pick ? toset(null) : toset(["m"])))) : local.table[id]], list(object({ id = string, name = string, type = string, required = bool, localized = bool, disabled = optional(bool, false), omitted = optional(bool, false) }))))
    eager    = can(convert([for id in sort(tolist(setintersection(toset(["m"]), toset(split(",", var.pick ? null : "m"))))) : local.table[id]], list(object({ id = string, name = string, type = string, required = bool, localized = bool, disabled = optional(bool, false), omitted = optional(bool, false) }))))
  }
}

output "managed" {
  value = {
    union        = [for f in contentful_content_type.union.fields : [f.id, tostring(f.disabled), tostring(f.omitted)]]
    intersection = [for f in contentful_content_type.intersection.fields : [f.id, tostring(f.disabled), tostring(f.omitted)]]
    subtraction  = [for f in contentful_content_type.subtraction.fields : [f.id, tostring(f.disabled), tostring(f.omitted)]]
  }
}

output "empty_numbers" {
  type  = list(object({ id = string, name = string, type = string, required = bool, localized = bool, disabled = optional(bool, false), omitted = optional(bool, false) }))
  value = local.rows_with_numbers
}

output "empty_objects" {
  value = can(convert([for id in sort(tolist(setunion(local.union, var.empty_objects))) : local.table[id]], list(object({ id = string, name = string, type = string, required = bool, localized = bool, disabled = optional(bool, false), omitted = optional(bool, false) }))))
}

variable "empty_numbers" {
  type    = set(number)
  default = []
}

variable "empty_objects" {
  type    = set(object({ key = string }))
  default = []
}

output "stable_first" {
  type  = object({ id = string, name = string, type = string, required = bool, localized = bool, disabled = optional(bool, false), omitted = optional(bool, false) })
  value = local.table[sort(tolist(setunion(toset(["m"]), toset(var.pick ? ["z"] : []))))[0]]
}

locals {
  rows_with_numbers = [for id in sort(tolist(setunion(local.union, var.empty_numbers))) : local.table[id]]
}
