resource "statusiq_incident_postmortem" "api_degraded" {
  status_page_id      = statusiq_status_page.acme.id
  incident_id         = statusiq_incident.api_degraded.id
  incident_start_time = statusiq_incident.api_degraded.start_time

  # Reviewers comment on the Markdown file, not on HCL.
  body         = file("${path.module}/postmortems/2026-12-13-api-degraded.md")
  publish      = true # false saves a draft
  notify_email = true
}
