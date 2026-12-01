resource "censusworkspace_custom_api_destination" "example" {
  _ {
    credentials = {
      api_version    = 1
      webhook_url    = "https://example.invalid/webhook"
      custom_headers = { unused = { shadowed = true } }
      custom_headers = {
        "x-example" = "${ {
          value     = "placeholder"
          is_secert = true
        } }"
        -1 = { value = "numeric", -2 = true }
      }
    }
  }
}
