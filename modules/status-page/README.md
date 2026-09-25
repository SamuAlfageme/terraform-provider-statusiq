# StatusIQ status page module

Creates a StatusIQ status page with its component groups and components from a single declarative map.

## Usage

```hcl
module "status_page" {
  source = "github.com/SamuAlfageme/terraform-provider-statusiq//modules/status-page?ref=v0.1.0"

  name         = "Acme Status"
  description  = "Real-time operational status of Acme services."
  company_name = "Acme Corporation"

  component_groups = {
    "Web" = {
      components = {
        "Website"   = { description = "www.acme.example", site24x7_automation = true }
        "Dashboard" = { description = "app.acme.example", site24x7_automation = true }
      }
    }
    "APIs" = {
      description = "Public APIs"
      components = {
        "Public API" = { site24x7_automation = true }
        "Webhooks"   = { email_automation = true }
      }
    }
    # Components without a group.
    "" = {
      components = {
        "Support" = {}
      }
    }
  }
}

output "status_page_url" {
  value = module.status_page.url
}
```

Configure the `statusiq` provider in the calling configuration (see the [provider documentation](../../docs/index.md)).

## Inputs

| Name | Description | Type | Default |
|------|-------------|------|---------|
| `name` | Public name of the status page. | `string` | n/a |
| `description` | Description of the status page. | `string` | `null` |
| `company_name` | Legal name of your organization. | `string` | `null` |
| `website_url` | URL visitors are sent to when clicking the logo. | `string` | `null` |
| `notification_from_email` | Sender address of notification emails. | `string` | `null` |
| `support_email` | Address receiving subscriber replies. | `string` | `null` |
| `footer` | Footer (`content`, `background_color`, `color`, `text_align`). | `object` | `null` |
| `component_groups` | Components keyed by group name (`""` = ungrouped). | `map(object)` | `{}` |

## Outputs

| Name | Description |
|------|-------------|
| `status_page_id` | ID of the status page. |
| `url` | Public URL of the status page. |
| `rss_url` | RSS feed URL. |
| `component_group_ids` | Group IDs by name. |
| `component_ids` | Component IDs keyed by `"<group>/<component>"`. |
| `automation_emails` | Email automation addresses of components with email automation enabled. |
