# A component whose status is driven by Site24x7 monitoring.
resource "statusiq_component" "api" {
  status_page_id      = statusiq_status_page.acme.id
  component_group_id  = statusiq_component_group.backend.id
  name                = "Public API"
  description         = "REST API at api.acme.example"
  site24x7_automation = true
}

# A component updated by email, e.g. from an alerting tool.
resource "statusiq_component" "billing" {
  status_page_id   = statusiq_status_page.acme.id
  name             = "Billing"
  email_automation = true
}

output "billing_automation_email" {
  value = statusiq_component.billing.automation_email
}
