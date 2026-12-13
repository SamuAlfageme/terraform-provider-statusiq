# OpenTofu / Terraform Provider for StatusIQ

[![Tests](https://github.com/SamuAlfageme/terraform-provider-statusiq/actions/workflows/test.yml/badge.svg)](https://github.com/SamuAlfageme/terraform-provider-statusiq/actions/workflows/test.yml)
[![Release](https://img.shields.io/github/v/release/SamuAlfageme/terraform-provider-statusiq)](https://github.com/SamuAlfageme/terraform-provider-statusiq/releases)
[![License: MPL-2.0](https://img.shields.io/badge/License-MPL_2.0-brightgreen.svg)](LICENSE)

Manage [StatusIQ](https://www.site24x7.com/statusiq/) (by Site24x7) status pages as code: status pages, component groups and components, with Site24x7 monitoring or email driving component status.

```hcl
resource "statusiq_status_page" "acme" {
  name         = "Acme Status"
  description  = "Real-time operational status of Acme services."
  company_name = "Acme Corporation"
}

resource "statusiq_component_group" "apis" {
  status_page_id = statusiq_status_page.acme.id
  name           = "APIs"
}

resource "statusiq_component" "public_api" {
  status_page_id      = statusiq_status_page.acme.id
  component_group_id  = statusiq_component_group.apis.id
  name                = "Public API"
  site24x7_automation = true # status follows Site24x7 monitoring
}
```

## Features

| Object | Resource | Data source |
|---|---|---|
| Status pages | [`statusiq_status_page`](docs/resources/status_page.md) | [`statusiq_status_page`](docs/data-sources/status_page.md) |
| Component groups | [`statusiq_component_group`](docs/resources/component_group.md) | [`statusiq_component_group`](docs/data-sources/component_group.md) |
| Components | [`statusiq_component`](docs/resources/component.md) | – |
| Site24x7 monitor imports | [`statusiq_site24x7_import`](docs/resources/site24x7_import.md) | – |
| Maintenance windows | [`statusiq_maintenance`](docs/resources/maintenance.md) | – |
| Incidents and their updates | [`statusiq_incident`](docs/resources/incident.md) | – |
| Incident postmortems | [`statusiq_incident_postmortem`](docs/resources/incident_postmortem.md) | – |

* Zoho OAuth 2.0 with automatic access token refresh from a refresh token
* All StatusIQ data centers (`us`, `eu`, `in`, `au`, `cn`), plus MSP and Business Unit accounts
* Site24x7 and email status automation on components
* Import support for every resource
* A reusable [`status-page` module](modules/status-page) that you can consume by Git URL

## Usage

### 1. Get credentials

Create a Zoho **Self Client** and a **refresh token** with the `StatusPages.Admin.All` scope (add `StatusPages.Operations.All` for incidents, maintenance windows and postmortems, and `Site24x7.Admin.Read` to use `statusiq_site24x7_import`). The [authentication guide](docs/guides/authentication.md) walks through each step.

### 2. Configure the provider

```hcl
terraform {
  required_providers {
    statusiq = {
      source  = "samualfageme/statusiq"
      version = "~> 0.1"
    }
  }
}

provider "statusiq" {
  data_center = "eu" # us (default), eu, in, au, cn
}
```

```shell
export STATUSIQ_CLIENT_ID=1000.XXXXXXXX
export STATUSIQ_CLIENT_SECRET=xxxxxxxx
export STATUSIQ_REFRESH_TOKEN=1000.xxxx.xxxx
tofu init && tofu plan
```

### 3. Or use the module

```hcl
module "status_page" {
  source = "github.com/SamuAlfageme/terraform-provider-statusiq//modules/status-page?ref=v0.1.0"

  name = "Acme Status"
  component_groups = {
    "Web" = {
      components = {
        "Website" = { site24x7_automation = true }
      }
    }
  }
}
```

The complete configuration is in [`examples/complete`](examples/complete), and the [provider docs](docs/index.md) cover every argument.

### Importing existing status pages

```shell
tofu import statusiq_status_page.acme <status_page_id>
tofu import statusiq_component_group.apis <status_page_id>/<component_group_id>
tofu import statusiq_component.public_api <status_page_id>/<component_id>
```

## Known limitations

* **Deleting status pages**: the public API documents no delete endpoint for status pages. On `destroy`, the provider tries the deletion. If the API refuses it, the page is removed from the state with a warning, and you delete it from the web client.
* **Choosing the Site24x7 monitor**: `site24x7_automation = true` turns on Site24x7-driven status updates. The public API does not expose *which* monitor feeds a component, so that association is made once in the web client. See the [Site24x7 guide](docs/guides/site24x7-monitors.md).
* **Status page preferences** (subscriptions, history, custom domain, etc.) are not managed yet.
* **Resolved incidents** are located by the API with their start time as well as their ID. Import active incidents, or keep `start_time` in the configuration. Updates cannot be posted on a resolved incident.
* **Maintenance reminders** a number of days in advance (`maintenance_notify_custom_pref`) are not managed yet.

## Roadmap

Incidents, incident updates, maintenance windows and postmortems can now be declared in code, so that review, approval and audit trail of customer communication come from the Git workflow:

```hcl
resource "statusiq_incident" "api_degraded" {
  status_page_id = statusiq_status_page.acme.id
  title          = "Elevated API error rates"
  severity       = "partial_outage"
  components     = [statusiq_component.public_api.id]

  update {
    state   = "investigating"
    message = "We are investigating increased 5xx responses."
  }
  # Append an update block to post the next update.
}
```

Planned, in rough order:

- [x] `statusiq_maintenance`: scheduled maintenance windows (once, daily, weekly and monthly)
- [x] `statusiq_incident`: incidents with state progress updates, which resolve on destroy
- [x] `statusiq_incident_postmortem`: postmortems of resolved incidents
- [ ] `statusiq_component` data source, to look components up by name
- [ ] `statusiq_incident_template`: reusable incident and maintenance templates
- [ ] Status page preferences, custom domain and security settings
- [ ] Subscribers and third-party components
- [ ] Example GitHub/GitLab pipelines where opening a merge request publishes an incident or maintenance window

## Development

Requirements: Go ≥ 1.26 and OpenTofu ≥ 1.6 (or Terraform ≥ 1.5).

```shell
make build      # build the provider binary
make test       # unit tests through OpenTofu against an in-memory fake API
make lint       # golangci-lint v2
make generate   # regenerate docs/ from the schema, examples/ and templates/
```

To run a locally built provider with `tofu`, point `dev_overrides` at your build directory:

```hcl
# ~/.tofurc
provider_installation {
  dev_overrides {
    "samualfageme/statusiq" = "/path/to/terraform-provider-statusiq"
  }
  direct {}
}
```

To try it without a StatusIQ account, serve the fake API:

```shell
STATUSIQ_FAKE_ADDR=127.0.0.1:8099 go test ./internal/provider -run TestServeFakeAPI -v -timeout 0
export STATUSIQ_API_BASE_URL=http://127.0.0.1:8099/sp/api STATUSIQ_ACCOUNTS_BASE_URL=http://127.0.0.1:8099
export STATUSIQ_CLIENT_ID=x STATUSIQ_CLIENT_SECRET=x STATUSIQ_REFRESH_TOKEN=x
```

See [AGENTS.md](AGENTS.md) for the project conventions.

## Releasing and publishing

Binaries are published as signed GitHub Releases, which the OpenTofu and Terraform registries index.

One-time setup:

1. Create a GPG signing key (RSA or DSA; the registries do not accept ECC):
   `gpg --full-generate-key`, then `gpg --armor --export-secret-keys <KEY_ID>`.
2. Add repository secrets `GPG_PRIVATE_KEY` (the armored private key) and `PASSPHRASE`.
3. **OpenTofu Registry**: submit the provider and your public key through the [opentofu/registry](https://github.com/opentofu/registry/issues/new/choose) issue forms ("Submit new Provider" and "Submit new Provider Signing Key").
4. *(Optional)* **Terraform Registry**: sign in at <https://registry.terraform.io>, publish the repository, and add the public key.

For each release:

1. Move the `Unreleased` entries in [CHANGELOG.md](CHANGELOG.md) under a new version heading.
2. Tag and push: `git tag v0.1.0 && git push origin v0.1.0`.
3. The [release workflow](.github/workflows/release.yml) builds, signs and publishes the release, and the registries pick it up automatically.

## License

[Mozilla Public License 2.0](LICENSE)
