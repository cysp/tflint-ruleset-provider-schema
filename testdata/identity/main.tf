terraform {
  required_providers {
    censusworkspace = {
      source  = "cysp/censusworkspace"
      version = "= 0.0.6"
    }
  }
}

provider "censusworkspace" {
  workspace_api_key = "placeholder"
}

locals {
  header_key = uuid()
  headers = merge(
    { (local.header_key) = { value = "overwritten", is_secert = true } },
    { (local.header_key) = { value = "effective", is_secret = true } },
  )
}

resource "censusworkspace_custom_api_destination" "merged" {
  name = "merged"

  credentials = {
    api_version    = 1
    webhook_url    = "https://example.invalid/webhook"
    custom_headers = local.headers
  }
}

output "merged_headers" {
  value = censusworkspace_custom_api_destination.merged.credentials.custom_headers
}
