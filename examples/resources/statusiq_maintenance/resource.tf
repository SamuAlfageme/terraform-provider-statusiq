# A one-off maintenance window, announced now and 24 hours before it starts.
resource "statusiq_maintenance" "db_upgrade" {
  status_page_id = statusiq_status_page.acme.id
  title          = "Database upgrade"
  description    = <<-EOT
    We are upgrading our primary database to improve performance.
    The dashboard may be read-only for up to 30 minutes.
  EOT

  frequency  = "once"
  timezone   = "Europe/Zurich"
  start_date = "2026-12-20"
  start_time = "06:00"
  end_date   = "2026-12-20"
  end_time   = "08:00"

  components   = [statusiq_component.dashboard.id, statusiq_component.database.id]
  notify_email = ["now", "24h_before", "at_start", "at_end"]
}

# A recurring window: every Sunday from 02:00 to 03:00.
resource "statusiq_maintenance" "weekly_patching" {
  status_page_id = statusiq_status_page.acme.id
  title          = "Weekly patching"
  frequency      = "weekly"
  start_day      = "sunday"
  start_time     = "02:00"
  end_day        = "sunday"
  end_time       = "03:00"
  components     = [statusiq_component.database.id]
}
