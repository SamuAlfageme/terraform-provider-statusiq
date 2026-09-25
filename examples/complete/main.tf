# A complete status page: groups of components, some driven by Site24x7 monitoring.
#
#   export STATUSIQ_CLIENT_ID=... STATUSIQ_CLIENT_SECRET=... STATUSIQ_REFRESH_TOKEN=...
#   tofu init && tofu apply

terraform {
  required_providers {
    statusiq = {
      source  = "samualfageme/statusiq"
      version = "~> 0.1"
    }
  }
}

provider "statusiq" {
  data_center = var.data_center
}

variable "data_center" {
  type    = string
  default = "us"
}

variable "services" {
  description = "Components to publish, keyed by group name."
  type = map(list(object({
    name        = string
    description = optional(string, "")
    site24x7    = optional(bool, true)
  })))
  default = {
    "Web" = [
      { name = "Website", description = "www.acme.example" },
      { name = "Dashboard", description = "app.acme.example" },
    ]
    "APIs" = [
      { name = "Public API", description = "api.acme.example" },
      { name = "Webhooks", site24x7 = false },
    ]
  }
}

resource "statusiq_status_page" "this" {
  name          = "Acme Status"
  description   = "Real-time operational status of Acme services."
  company_name  = "Acme Corporation"
  website_url   = "https://www.acme.example"
  support_email = "support@acme.example"
}

resource "statusiq_component_group" "this" {
  for_each = var.services

  status_page_id = statusiq_status_page.this.id
  name           = each.key
}

locals {
  components = merge([
    for group, items in var.services : {
      for item in items : "${group}/${item.name}" => merge(item, { group = group })
    }
  ]...)
}

resource "statusiq_component" "this" {
  for_each = local.components

  status_page_id      = statusiq_status_page.this.id
  component_group_id  = statusiq_component_group.this[each.value.group].id
  name                = each.value.name
  description         = each.value.description
  site24x7_automation = each.value.site24x7
}

output "status_page_url" {
  value = statusiq_status_page.this.url
}
