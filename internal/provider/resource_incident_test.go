package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const incidentHead = `
resource "statusiq_incident" "api" {
  status_page_id = statusiq_status_page.test.id
  title          = %q
  severity       = "partial_outage"
  components     = [statusiq_component.api.id]
  start_time     = "2026-12-13 09:30:00"
  notify_email   = true
`

const firstUpdate = `
  update {
    state   = "investigating"
    message = %q
  }
`

const secondUpdate = `
  update {
    state        = "identified"
    message      = "A faulty deploy was identified and is being rolled back."
    private      = true
    notify_email = false
  }
`

const resolvedUpdate = `
  update {
    state   = "resolved"
    message = "The rollback is complete and error rates are back to normal."
  }
`

func incidentConfig(title, firstMessage string, updates ...string) string {
	out := fmt.Sprintf(incidentHead, title) + fmt.Sprintf(firstUpdate, firstMessage)
	for _, u := range updates {
		out += u
	}
	return out + "}\n"
}

func (f *fakeStatusIQ) onlyIncident() (*fakeIncident, error) {
	if len(f.incidents) != 1 {
		return nil, fmt.Errorf("expected 1 incident, found %d", len(f.incidents))
	}
	for _, inc := range f.incidents {
		return inc, nil
	}
	return nil, nil
}

func TestIncidentResource(t *testing.T) {
	fake, srv := newFakeStatusIQ(t)
	base := opsBase(srv.URL)
	const title = "Elevated error rates on the Public API"
	const msg = "We are seeing elevated 5xx responses and are investigating."

	postmortem := `
resource "statusiq_incident_postmortem" "api" {
  status_page_id      = statusiq_status_page.test.id
  incident_id         = statusiq_incident.api.id
  incident_start_time = statusiq_incident.api.start_time
  body                = %q
  publish             = %t
}
`

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: base + `
resource "statusiq_incident" "bad" {
  status_page_id = statusiq_status_page.test.id
  title          = "Bad"
  severity       = "major_outage"
  components     = [statusiq_component.api.id]

  update {
    state   = "investigating"
    message = "Private first update"
    private = true
  }
}
`,
				ExpectError: mustRegexp(`First update cannot be private`),
			},
			{
				Config:      base + incidentConfig(title, msg, resolvedUpdate, secondUpdate),
				ExpectError: mustRegexp(`Update after resolution`),
			},
			// Open the incident.
			{
				Config: base + incidentConfig(title, msg),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("statusiq_incident.api", "id"),
					resource.TestCheckResourceAttr("statusiq_incident.api", "state", "investigating"),
					resource.TestCheckResourceAttr("statusiq_incident.api", "resolved", "false"),
					resource.TestCheckResourceAttr("statusiq_incident.api", "update.#", "1"),
					resource.TestCheckResourceAttrSet("statusiq_incident.api", "update.0.id"),
					resource.TestCheckResourceAttrSet("statusiq_incident.api", "update.0.posted_at"),
					func(_ *terraform.State) error {
						inc, err := fake.onlyIncident()
						if err != nil {
							return err
						}
						if inc.data["incident_severity_id"] != float64(5) || inc.data["incident_desc"] != msg {
							return fmt.Errorf("unexpected incident %v", inc.data)
						}
						return nil
					},
				),
			},
			// Post a private update that overrides the email notification.
			{
				Config: base + incidentConfig(title, msg, secondUpdate),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("statusiq_incident.api", "state", "identified"),
					resource.TestCheckResourceAttr("statusiq_incident.api", "update.#", "2"),
					resource.TestCheckResourceAttrSet("statusiq_incident.api", "update.1.id"),
					func(_ *terraform.State) error {
						b := fake.lastStatusUpdate
						if b["is_private"] != true || b["notify_email_subscribers"] != false || b["incident_status_id"] != float64(12) {
							return fmt.Errorf("unexpected status update request %v", b)
						}
						return nil
					},
				),
			},
			// Correct the first update and the title in place.
			{
				Config: base + incidentConfig("Errors on the Public API", "We are investigating elevated 5xx responses.", secondUpdate),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("statusiq_incident.api", "title", "Errors on the Public API"),
					resource.TestCheckResourceAttr("statusiq_incident.api", "update.0.message", "We are investigating elevated 5xx responses."),
					func(_ *terraform.State) error {
						inc, _ := fake.onlyIncident()
						if len(inc.updates) != 2 || inc.updates[0]["incident_status_desc"] != "We are investigating elevated 5xx responses." {
							return fmt.Errorf("first update was not corrected in place: %v", inc.updates)
						}
						return nil
					},
				),
			},
			{
				ResourceName:      "statusiq_incident.api",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: importID("statusiq_incident.api", "status_page_id", "id"),
				ImportStateVerifyIgnore: []string{
					"notify_email", "update.0.private", "update.0.notify_email", "update.0.notify_sms",
					"update.1.private", "update.1.notify_email", "update.1.notify_sms",
				},
			},
			// Removing a posted update is refused.
			{
				Config:      base + incidentConfig("Errors on the Public API", "We are investigating elevated 5xx responses."),
				ExpectError: mustRegexp(`Posted updates cannot be removed`),
			},
			// Resolve, and write the postmortem in the same apply.
			{
				Config: base + incidentConfig("Errors on the Public API", "We are investigating elevated 5xx responses.", secondUpdate, resolvedUpdate) +
					fmt.Sprintf(postmortem, "## Root cause\n\nA bad deploy.\n", true),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("statusiq_incident.api", "state", "resolved"),
					resource.TestCheckResourceAttr("statusiq_incident.api", "resolved", "true"),
					resource.TestCheckResourceAttrPair("statusiq_incident_postmortem.api", "id", "statusiq_incident.api", "id"),
					resource.TestCheckResourceAttrSet("statusiq_incident_postmortem.api", "published_at"),
				),
			},
			{
				ResourceName:      "statusiq_incident_postmortem.api",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: importID("statusiq_incident_postmortem.api", "status_page_id", "incident_id", "incident_start_time"),
			},
			// Edit a resolved incident and turn the postmortem into a draft.
			{
				Config: base + incidentConfig("Errors on the Public API (resolved)", "We are investigating elevated 5xx responses.", secondUpdate, resolvedUpdate) +
					fmt.Sprintf(postmortem, "## Root cause\n\nA bad deploy, caught late.\n", false),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("statusiq_incident.api", "title", "Errors on the Public API (resolved)"),
					resource.TestCheckResourceAttr("statusiq_incident_postmortem.api", "body", "## Root cause\n\nA bad deploy, caught late.\n"),
					resource.TestCheckNoResourceAttr("statusiq_incident_postmortem.api", "published_at"),
				),
			},
		},
		CheckDestroy: func(_ *terraform.State) error {
			// The default on_destroy keeps the resolved incident as history.
			inc, err := fake.onlyIncident()
			if err != nil {
				return err
			}
			if !inc.resolved || len(inc.updates) != 3 {
				return fmt.Errorf("expected the resolved incident with 3 updates to remain, got %d updates", len(inc.updates))
			}
			if len(fake.postmortems) != 0 {
				return fmt.Errorf("postmortem left after destroy")
			}
			return nil
		},
	})
}

func TestIncidentResolveOnDestroy(t *testing.T) {
	fake, srv := newFakeStatusIQ(t)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: opsBase(srv.URL) + `
resource "statusiq_incident" "api" {
  status_page_id  = statusiq_status_page.test.id
  title           = "Slow dashboard"
  severity        = "degraded_performance"
  components      = [statusiq_component.api.id]
  timezone        = "Europe/Zurich"
  resolve_message = "Fixed."

  update {
    state   = "acknowledged"
    message = "We are looking into slow page loads."
  }
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("statusiq_incident.api", "start_time"),
					resource.TestCheckResourceAttr("statusiq_incident.api", "state", "acknowledged"),
				),
			},
		},
		CheckDestroy: func(_ *terraform.State) error {
			inc, err := fake.onlyIncident()
			if err != nil {
				return err
			}
			last := inc.updates[len(inc.updates)-1]
			if !inc.resolved || last["incident_status_desc"] != "Fixed." {
				return fmt.Errorf("incident was not resolved on destroy: %v", inc.updates)
			}
			return nil
		},
	})
}

func TestIncidentDeleteOnDestroy(t *testing.T) {
	fake, srv := newFakeStatusIQ(t)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: opsBase(srv.URL) + `
resource "statusiq_incident" "test" {
  status_page_id = statusiq_status_page.test.id
  title          = "Test incident"
  severity       = "major_outage"
  components     = [statusiq_component.api.id, statusiq_component.db.id]
  on_destroy     = "delete"

  update {
    state   = "investigating"
    message = "Testing."
  }
}
`,
				Check: resource.TestCheckResourceAttr("statusiq_incident.test", "components.#", "2"),
			},
		},
		CheckDestroy: func(_ *terraform.State) error {
			if len(fake.incidents) != 0 {
				return fmt.Errorf("%d incidents left after destroy", len(fake.incidents))
			}
			return nil
		},
	})
}
