resource "statusiq_incident" "api_degraded" {
  status_page_id = statusiq_status_page.acme.id
  title          = "Elevated error rates on the Public API"
  severity       = "partial_outage" # or degraded_performance, major_outage
  components     = [statusiq_component.public_api.id]
  timezone       = "Europe/Zurich"
  notify_email   = true

  # The first update opens the incident.
  update {
    state   = "investigating"
    message = "We are seeing elevated 5xx responses on the Public API and are investigating."
  }

  # Each new update is a new block at the end.
  update {
    state   = "identified"
    message = "A faulty deploy was identified and is being rolled back."
  }

  # An internal note, not shown on the status page.
  update {
    state   = "identified"
    message = "Rollback started by on-call, ETA 10 minutes."
    private = true
  }

  update {
    state   = "resolved"
    message = "The rollback is complete and error rates are back to normal."
  }
}
