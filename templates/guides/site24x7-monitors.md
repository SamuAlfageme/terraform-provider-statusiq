---
page_title: "Linking components to Site24x7 monitors"
subcategory: "Guides"
description: |-
  How to let Site24x7 monitoring drive the status of StatusIQ components.
---

# Linking components to Site24x7 monitors

StatusIQ is built into [Site24x7](https://www.site24x7.com). When a Site24x7 monitor goes down, the status of the linked StatusIQ component can change automatically, and an incident can be created.

## Enable Site24x7 automation on a component

Set `site24x7_automation = true` on the component:

```terraform
resource "statusiq_component" "website" {
  status_page_id      = statusiq_status_page.acme.id
  name                = "Website"
  site24x7_automation = true
}
```

This enables the *Update status via Site24x7 Monitoring* automation (StatusIQ automation ID `1`) on the component.

## Associate the monitor

The public StatusIQ API accepts the automation flag, but it does not document how to pick *which* Site24x7 monitor or monitor group feeds the component. Until it does, finish the association in the StatusIQ web client:

1. Open the status page → **Components** → edit the component.
2. Under **Automate status updates** → **Update status via Site24x7 Monitoring**, pick the monitor or monitor group in **Associated Site24x7 Monitor**.
3. Save.

This association is not managed by OpenTofu, so later `tofu apply` runs leave it untouched.

-> **Tip:** to adopt many existing monitors at once, use **Add Component → Import monitors from Site24x7** in the web client, then bring the generated components under management with `tofu import` (or `import` blocks).

```terraform
import {
  to = statusiq_component.website
  id = "${statusiq_status_page.acme.id}/123412341234123413"
}
```

## Status mapping

The mapping between Site24x7 monitor states and StatusIQ component statuses, and whether a status change opens an incident, is configured per status page under **Settings → Automation → Site24x7** in the web client.

| ID | StatusIQ component status |
|----|---------------------------|
| 1  | Operational               |
| 2  | Informational             |
| 3  | Degraded Performance      |
| 4  | Under Maintenance         |
| 5  | Partial Outage            |
| 6  | Major Outage              |
