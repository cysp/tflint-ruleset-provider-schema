provider "census" {
  alias             = "example"
  workspace_api_key = "placeholder"
}

resource "censusworkspace_custom_api_destination" "example" {
  provider = census.example
  name     = "example"

  credentials = {
    api_version    = 1
    webhook_url    = "https://example.invalid/webhook"
    custom_headers = { "x-example" = { value = "overridden", is_secert = true } }
  }
}

locals {
  header = { value = "shared", is_secert = true }
}
