data "statusiq_component_group" "backend" {
  status_page_id = data.statusiq_status_page.main.id
  name           = "Backend"
}

resource "statusiq_component" "queue" {
  status_page_id     = data.statusiq_status_page.main.id
  component_group_id = data.statusiq_component_group.backend.id
  name               = "Job queue"
}
