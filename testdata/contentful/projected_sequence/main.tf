terraform {
  required_providers {
    contentful = {
      source  = "cysp/contentful"
      version = "~> 0.3.1"
    }
  }
}

provider "contentful" { access_token = "placeholder" }

variable "byline" {
  type     = bool
  nullable = false
}

variable "other" {
  type     = string
  nullable = false
}

variable "private" {
  type      = bool
  sensitive = true
}

locals {
  bad       = { id = "bad", disbaled = true }
  good      = { id = "good", disabled = true }
  ids       = setunion(toset(["status"]), toset(var.byline ? ["byline"] : []))
  ordered   = sort(tolist(local.ids))
  exact     = [for id in local.ordered : id if id == "status"]
  optional  = [for id in local.ordered : id if id == "byline"]
  coalesced = [for id in toset(["status", var.other]) : 1]

  same        = tolist(local.exact) == tolist(["status"])
  nonempty    = anytrue([length([for id in local.ids : id]) > 0]) && length(reverse([for id in local.ids : 7])) <= 2
  before_body = join(",", [for id in local.ordered : { status = "ok" }[id] if id == "status"]) == "ok"
  failed_body = join(",", try([for id in local.ordered : { status = "ok" }[id]], [])) == "ok"
  failed_test = join(",", try([for id in local.ordered : "ok" if { status = true }[id]], [])) == "ok"
}

output "rows" {
  type = list(object({ id = string, disabled = optional(bool, false) }))
  value = [
    local.same ? local.bad : local.good,
    join(",", concat([], local.exact)) == "status" ? local.bad : local.good,
    tolist(concat([12], local.exact)) == tolist(["12", "status"]) ? local.bad : local.good,
    join(",", flatten([local.exact])) == "status" ? local.bad : local.good,
    reverse(local.exact) == ["status"] ? local.bad : local.good,
    reverse(tolist(local.exact)) == ["status"] ? local.bad : local.good,
    length(local.exact) == 1 ? local.bad : local.good,
    local.nonempty ? local.bad : local.good,
    length(local.coalesced) > 0 ? local.bad : local.good,
    length(local.coalesced) > 1 ? local.bad : local.good,
    join(",", local.optional) == "byline" ? local.bad : local.good,
    join(",", reverse(local.ordered)) == "status,byline" ? local.bad : local.good,
    local.before_body ? local.bad : local.good,
    local.failed_body ? local.bad : local.good,
    local.failed_test ? local.bad : local.good,
    reverse(tolist(local.exact)) == tolist(["status"]) ? local.bad : local.good,
    join(",", try(tolist(concat(local.exact, [{ id = "incompatible" }])), ["status"])) == "status" ? local.bad : local.good,
    join(",", try(tolist(concat(local.exact, [for id in local.optional : { id = id }])), [])) == "status" ? local.bad : local.good,
  ]
}

output "private" {
  sensitive = true
  type      = object({ id = string, disabled = optional(bool, false) })
  value     = length([for id in local.ordered : id if var.private]) > 0 ? local.bad : local.good
}

output "deferred" {
  type  = object({ id = string, disabled = optional(bool, false) })
  value = join(",", [for id in local.ordered : uuid() if id == "status"]) == "sample" ? local.bad : local.good
}

locals {
  first = { id = "good", name = "Good", type = "Symbol", required = false, localized = false, disabled = true }
  field = { id = "bad", name = "Bad", type = "Symbol", required = false, localized = false, disbaled = true }
}

resource "contentful_content_type" "article" {
  space_id        = "example"
  environment_id  = "test"
  content_type_id = "article"
  name            = "Article"
  description     = ""
  display_field   = "good"
  fields          = concat([local.first], [for i in [0] : local.field if local.same])
}

resource "contentful_content_type" "caught" {
  space_id        = "example"
  environment_id  = "test"
  content_type_id = "caught"
  name            = "Caught"
  description     = ""
  display_field   = "good"
  fields          = concat([local.first], [for i in [0] : local.field if local.failed_body])
}

output "fields" {
  value = [for fields in [contentful_content_type.article.fields, contentful_content_type.caught.fields] :
    [for field in fields : { id = field.id, disabled = field.disabled }]
  ]
}

output "encoded" {
  type  = object({ id = string, disabled = optional(bool, false) })
  value = jsonencode(local.exact) == jsonencode(["status"]) ? local.bad : local.good
}

output "direct" {
  type  = list(object({ disabled = optional(bool, false) }))
  value = [for id in local.ids : { disbaled = true } if id == "status"]
}

output "ordered" {
  type  = list(object({ disabled = optional(bool, false) }))
  value = [for id in sort(tolist(local.ids)) : { disbaled = true } if id == "status"]
}

output "nested" {
  type  = object({ id = string, disabled = optional(bool, false) })
  value = jsonencode([for id in local.ordered : { exact = local.exact } if id == "status"]) == jsonencode([{ exact = ["status"] }]) ? local.bad : local.good
}

output "more_than_one" {
  type  = object({ id = string, disabled = optional(bool, false) })
  value = length([for id in local.ids : id]) > 1 ? local.bad : local.good
}

locals {
  mixed = concat(tolist([12]), tolist(local.exact)) == tolist(["12", "status"])
}

output "mixed_lists" {
  type  = object({ id = string, disabled = optional(bool, false) })
  value = local.mixed ? local.good : local.bad
}

locals {
  tags = setunion(local.ids, toset(["slug"]))
  rows = [for id in local.tags : { id = id } if id != "byline"]
}

output "at_least_two" {
  type  = object({ id = string, disabled = optional(bool, false) })
  value = length([for id in local.tags : 7]) >= 2 ? local.bad : local.good
}

output "ordered_ids" {
  type  = object({ id = string, disabled = optional(bool, false) })
  value = join("/", local.rows[*].id) == "slug/status" ? local.bad : local.good
}

output "mixed_true" {
  type  = object({ id = string, disabled = optional(bool, false) })
  value = local.mixed ? local.bad : local.good
}
