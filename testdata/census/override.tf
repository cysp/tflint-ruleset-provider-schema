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
        shared = merge(local.header, { value = "merged" })
        # tflint-ignore: provider_schema_discarded_object_attribute # This header intentionally projects the wider object.
        projected = merge(local.wide, {})
        -1        = { value = "numeric", -2 = true }
      }
    }
  }
}
