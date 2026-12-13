# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.3.0] - 2026-12-13

### Added

- Resource `statusiq_maintenance`, which schedules maintenance windows (once, daily, weekly, monthly by date and monthly by day) with email and SMS notification preferences.
- Resource `statusiq_incident`, which publishes an incident and its status updates as `update` blocks. Posted updates can be corrected in place but not removed, and destroying the incident resolves it by default (`on_destroy`).
- Resource `statusiq_incident_postmortem`, which writes, publishes or drafts the postmortem of a resolved incident.

These resources need the `StatusPages.Operations.All` OAuth scope.

## [0.2.0] - 2026-09-30

### Added

- Resource `statusiq_site24x7_import`, which imports a Site24x7 monitor as a component, or a monitor group as a component group, linked to its monitors. It uses an undocumented StatusIQ endpoint, waits for the asynchronous import to finish, and needs the `Site24x7.Admin.Read` OAuth scope.

## [0.1.0] - 2026-09-25

Initial MVP release.

### Added

- Provider configuration with Zoho OAuth 2.0 authentication: refresh token flow with automatic access token renewal, or a static access token. Credentials can be set in the configuration or through `STATUSIQ_*` environment variables.
- Support for all StatusIQ data centers (`us`, `eu`, `in`, `au`, `cn`), custom endpoints, and MSP (`mc_zaaid`) and Business Unit (`zaaid`) accounts.
- Automatic retries with exponential backoff on HTTP 429 and 5xx responses.
- Resource `statusiq_status_page`.
- Resource `statusiq_component_group`.
- Resource `statusiq_component`, with Site24x7 and email status automation.
- Data source `statusiq_status_page`, which looks up a page by ID or name.
- Data source `statusiq_component_group`, which looks up a group by ID or name.
- Reusable `modules/status-page` module.
- Registry-style documentation, an authentication guide and a Site24x7 monitors guide.

### Known limitations

- The public StatusIQ API does not document deleting status pages. If deletion is refused, the page is removed from the state with a warning.
- The Site24x7 monitor associated with a component must be picked in the web client.

[Unreleased]: https://github.com/SamuAlfageme/terraform-provider-statusiq/compare/v0.3.0...HEAD
[0.3.0]: https://github.com/SamuAlfageme/terraform-provider-statusiq/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/SamuAlfageme/terraform-provider-statusiq/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/SamuAlfageme/terraform-provider-statusiq/releases/tag/v0.1.0
