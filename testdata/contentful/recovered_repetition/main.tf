terraform {
  required_providers {
    contentful = {
      source  = "cysp/contentful"
      version = "= 0.3.1"
    }
  }
}

provider "contentful" { access_token = "placeholder" }

variable "q" { type = bool }

locals {
  ids         = try([["active"]][var.q ? 0 : 0], [])
  keyed       = try([{ active = true }][var.q ? 0 : 0], {})
  bad         = { id = "bad", disbaled = true }
  good        = { id = "ok", disabled = true }
  base        = { name = "Field", type = "Symbol", required = false, localized = false }
  placeholder = { id = "anchor", disabled = true }
  anchor      = merge(local.base, local.placeholder)
}
