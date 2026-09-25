# Look up a status page created outside of OpenTofu.
data "statusiq_status_page" "main" {
  name = "Acme Status"
}

resource "statusiq_component" "cdn" {
  status_page_id = data.statusiq_status_page.main.id
  name           = "CDN"
}
