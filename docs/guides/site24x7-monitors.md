---
page_title: "Linking components to Site24x7 monitors"
subcategory: "Guides"
description: |-
  How to let Site24x7 monitoring drive the status of StatusIQ components.
---

# Linking components to Site24x7 monitors

StatusIQ is built into [Site24x7](https://www.site24x7.com). When a Site24x7 monitor goes down, the status of the linked StatusIQ component can change automatically, and an incident can be created.

There are two ways to do this:

* **Import monitors with `statusiq_site24x7_import`** (recommended). StatusIQ creates the components and links each one to its monitor.
* **Enable automation on a `statusiq_component`**, and pick the monitor in the web client.

## Import monitors and monitor groups

`statusiq_site24x7_import` does the same as **Add Component → Import resources from Site24x7** in the web client. A monitor becomes a component, and a monitor group becomes a component group with one component per monitor:

```terraform
resource "statusiq_site24x7_import" "api" {
  status_page_id = statusiq_status_page.acme.id
  monitor_id     = "123412341234123450"
}

resource "statusiq_site24x7_import" "platform" {
  status_page_id          = statusiq_status_page.acme.id
  monitor_group_id        = "123412341234123460"
  sync_with_monitor_group = true
}
```

Things to know:

* The OAuth token needs the `Site24x7.Admin.Read` scope, on top of the StatusIQ scopes. See the [authentication guide](authentication.md).
* The monitor and monitor group IDs are in the Site24x7 web client URLs, or in the [Site24x7 API](https://www.site24x7.com/help/api/) (`GET /api/monitors`, `GET /api/monitor_groups`).
* StatusIQ imports asynchronously. `tofu apply` waits until the components show up, for up to 10 minutes by default (`timeouts { create = "..." }`). Importing is idempotent, so if apply times out, running it again resumes waiting without creating duplicates.
* With `sync_with_monitor_group = true`, StatusIQ adds and removes components as the monitor group changes. Don't manage those components with `statusiq_component` as well.
* vCenter, Domain Expiry, Amazon, Brand Reputation, RUM and Malware Scan monitors can't be imported.
* This uses an endpoint that the public StatusIQ API does not document, so it may change without notice.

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

The component API accepts the automation flag, but it does not document how to pick *which* Site24x7 monitor or monitor group feeds the component. For components that you create with `statusiq_component`, finish the association in the StatusIQ web client:

1. Open the status page → **Components** → edit the component.
2. Under **Automate status updates** → **Update status via Site24x7 Monitoring**, pick the monitor or monitor group in **Associated Site24x7 Monitor**.
3. Save.

This association is not managed by OpenTofu, so later `tofu apply` runs leave it untouched.

-> **Tip:** components that were already imported in the web client can be adopted with `tofu import`, either with `statusiq_site24x7_import` (`<status_page_id>/monitor/<monitor_id>`) or one by one with `statusiq_component`.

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
