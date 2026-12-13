# AGENTS.md

Instructions for AI coding agents (and humans) working on this repository.

## What this is

An OpenTofu/Terraform provider for [StatusIQ](https://www.site24x7.com/statusiq/) status pages. It is written in Go with the [terraform-plugin-framework](https://developer.hashicorp.com/terraform/plugin/framework) and protocol v6. The registry address is `samualfageme/statusiq`.

API reference: <https://www.site24x7.com/help/statusiq/api/>. This single page covers the whole API. The "Constants" section lists the numeric IDs for statuses, automations, incident states, etc.

## Layout

```
main.go                         provider entrypoint; `go generate` builds the docs
internal/client/                StatusIQ HTTP client (OAuth, envelope, errors, one file per API area)
internal/provider/              provider, resources (resource_*.go), data sources (data_source_*.go)
internal/provider/fake_server_test.go   in-memory fake StatusIQ API used by all provider tests
examples/                       HCL snippets embedded in the docs (the paths are a tfplugindocs convention)
templates/                      doc templates; templates/guides/*.md are copied verbatim
docs/                           GENERATED: never edit by hand
modules/status-page/            reusable module consumed by Git URL
```

## Commands

```shell
make build        # go build
make test         # all tests through OpenTofu (requires `tofu` on PATH)
make test-terraform
make lint         # golangci-lint v2 (CI uses the latest v2)
make generate     # regenerate docs/ — run after ANY schema, example or template change
tofu fmt -recursive examples modules
```

Before you finish a change, run all of these and make sure they pass:

1. `go vet ./... && make lint`
2. `make test`
3. `make generate`, and commit the resulting `docs/` changes. CI fails if `docs/` is stale.

## Conventions

- **Client first.** Add API calls to `internal/client` as typed methods: `CreateX` / `GetX` / `UpdateX` / `DeleteX` / `ListX`. Request structs use pointer fields with `omitempty` for optional values. Response structs use `FlexString` for IDs and `FlexInt` for numeric enums, because the API is inconsistent about strings versus numbers.
- **API quirks to remember:**
  - Every response is wrapped as `{"code": 0, "message": "...", "data": ...}`. A non-zero `code` is an error even with HTTP 200 (`client.Do` handles this).
  - Send `Accept: application/json; version=2.0` and `Authorization: Zoho-oauthtoken <token>`.
  - Status page deletion is undocumented. The resource tolerates 404/405 and warns instead of failing.
  - Component group create ignores the description. The resource sets it with a follow-up PUT.
  - Component GET responses omit `automate_emailid`, so the last known value is kept in state.
  - The examples in the official docs contain JSON typos. Trust the parameter tables over the examples.
- **Resources:**
  - `id` is the StatusIQ ID. Child resources carry `status_page_id` with `RequiresReplace`, and are imported as `<status_page_id>/<id>`.
  - Optional attributes that the server defaults are `Optional + Computed` with `UseStateForUnknown`.
  - Operational data, such as component `status`, is `Computed` only.
  - On read, a 404 means `resp.State.RemoveResource`.
  - Every attribute needs a `MarkdownDescription`: it becomes the docs.
- **Tests:**
  - Every resource and data source needs `resource.UnitTest` coverage against `newFakeStatusIQ`. Cover create, update, import, and destroy (`CheckDestroy`).
  - When you add an endpoint, extend the fake server so that it mimics the documented behavior, including its quirks.
  - Tests must never need real credentials.
- **Docs:** for each new resource, add `examples/resources/<type>/resource.tf` and `import.sh`, then run `make generate`.
- **Changelog:** add an entry under `## [Unreleased]` in `CHANGELOG.md` for every user-facing change.
- **Commits:** use Conventional Commits (`feat:`, `fix:`, `docs:`, `ci:`, `chore:`), with one feature per commit.
- **Secrets:** never commit credentials or `.tfstate`. Use `STATUSIQ_*` environment variables.

## Incidents, maintenance and postmortems

`statusiq_incident`, `statusiq_incident_postmortem` and `statusiq_maintenance` use the `StatusPages.Operations.*` scopes. API quirks they handle:

- Resolving an incident (a status update with state `14`) moves it from `/incidents/active/{id}` to `/incidents/resolved/{id}`. Resolved incidents, and their postmortems, are located with a `start_date=yyyy-MM-dd HH:mm` query as well as the ID, so the incident's `start_time` is kept in state.
- New status updates can only be posted on active incidents. Posted updates can be edited with a PUT on either list.
- The API lists status updates newest first; the provider sorts them by `status_updated_at`.
- The first status update is created with the incident, from `incident_desc` and `incident_status_id`, and cannot be private.
- Maintenance notification moments are the `mnp_*` keys of `maintenance_notify_pref` (`client.MaintenanceNotifyKeys`).

Model states and statuses as readable strings in the schema (e.g. `"investigating"`), and map them to the numeric constants in the client layer.

## Releasing

Tag `vX.Y.Z` on `main` after moving the `Unreleased` changelog entries under that version. `.github/workflows/release.yml` runs GoReleaser with GPG signing. The secrets `GPG_PRIVATE_KEY` and `PASSPHRASE` must exist.
