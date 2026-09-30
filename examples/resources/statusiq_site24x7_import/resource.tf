resource "statusiq_status_page" "acme" {
  name = "Acme Status"
}

# A single Site24x7 monitor becomes a component.
resource "statusiq_site24x7_import" "api" {
  status_page_id = statusiq_status_page.acme.id
  monitor_id     = "123412341234123450"
}

# A monitor group becomes a component group, with one component per monitor.
# With sync_with_monitor_group, StatusIQ keeps the members in sync with the group.
resource "statusiq_site24x7_import" "platform" {
  status_page_id          = statusiq_status_page.acme.id
  monitor_group_id        = "123412341234123460"
  sync_with_monitor_group = true

  timeouts {
    create = "15m"
  }
}
