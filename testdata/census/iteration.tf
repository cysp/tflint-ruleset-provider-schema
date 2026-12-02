locals {
  shared_record = {
    header = { value = "shared", is_secrt = true }
    run_id = uuid()
  }
}

resource "censusworkspace_custom_api_destination" "iterated" {
  provider = census.example
  for_each = {
    direct = { header = { value = "direct", is_secert = true }, run_id = uuid() }
    shared = local.shared_header_record
  }
  name = each.key

  credentials = {
    api_version    = 1
    webhook_url    = "https://example.invalid/webhook"
    custom_headers = { (each.key) = each.value.header }
  }
}

output "iterated_secrets" {
  value = { for key, destination in censusworkspace_custom_api_destination.iterated : key => destination.credentials.custom_headers[key].is_secret }
}
