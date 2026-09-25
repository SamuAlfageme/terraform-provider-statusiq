# A complete status page built with the reusable status-page module.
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
  data_center = "us"
}

module "status_page" {
  # From another repository, use:
  # source = "github.com/SamuAlfageme/terraform-provider-statusiq//modules/status-page?ref=v0.1.0"
  source = "../../modules/status-page"

  name          = "Acme Status"
  description   = "Real-time operational status of Acme services."
  company_name  = "Acme Corporation"
  website_url   = "https://www.acme.example"
  support_email = "support@acme.example"

  component_groups = {
    "Web" = {
      components = {
        "Website"   = { description = "www.acme.example", site24x7_automation = true }
        "Dashboard" = { description = "app.acme.example", site24x7_automation = true }
      }
    }
    "APIs" = {
      description = "Public APIs and integrations"
      components = {
        "Public API" = { description = "api.acme.example", site24x7_automation = true }
        "Webhooks"   = { email_automation = true }
      }
    }
    "" = {
      components = {
        "Support portal" = {}
      }
    }
  }
}

output "status_page_url" {
  value = module.status_page.url
}

output "automation_emails" {
  value = module.status_page.automation_emails
}
