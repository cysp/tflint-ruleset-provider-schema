output "headers" {
  value = {
    native     = censusworkspace_custom_api_destination.example.credentials.custom_headers["x-example"]
    shared     = censusworkspace_custom_api_destination.example.credentials.custom_headers["shared"]
    numeric    = censusworkspace_custom_api_destination.example.credentials.custom_headers["-1"]
    json       = censusworkspace_custom_api_destination.json.credentials.custom_headers["x-example"]
    dynamic    = censusworkspace_custom_api_destination.json.credentials.custom_headers["x-dynamic"]
    projection = censusworkspace_custom_api_destination.json.credentials.custom_headers["x-projection"]
  }
}
