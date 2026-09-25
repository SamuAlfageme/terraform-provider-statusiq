resource "statusiq_component_group" "backend" {
  status_page_id = statusiq_status_page.acme.id
  name           = "Backend"
  description    = "Public APIs and background workers"

  # Keep member components when the group is destroyed (default).
  delete_components_on_destroy = false
}
