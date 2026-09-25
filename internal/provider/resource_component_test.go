package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestComponentResource(t *testing.T) {
	fake, srv := newFakeStatusIQ(t)

	base := providerBlock(srv.URL) + `
resource "statusiq_status_page" "test" {
  name = "Acme Status"
}

resource "statusiq_component_group" "backend" {
  status_page_id = statusiq_status_page.test.id
  name           = "Backend"
}
`
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: base + `
resource "statusiq_component" "api" {
  status_page_id      = statusiq_status_page.test.id
  component_group_id  = statusiq_component_group.backend.id
  name                = "Public API"
  description         = "REST API"
  site24x7_automation = true
  email_automation    = true
}

resource "statusiq_component" "web" {
  status_page_id = statusiq_status_page.test.id
  name           = "Website"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("statusiq_component.api", "component_group_id", "statusiq_component_group.backend", "id"),
					resource.TestCheckResourceAttr("statusiq_component.api", "site24x7_automation", "true"),
					resource.TestCheckResourceAttr("statusiq_component.api", "email_automation", "true"),
					resource.TestMatchResourceAttr("statusiq_component.api", "automation_email", mustRegexp(`^component\+\d+@site24xsignals\.com$`)),
					resource.TestCheckResourceAttr("statusiq_component.api", "status", "1"),
					resource.TestMatchResourceAttr("statusiq_component.api", "url", mustRegexp(`#/components/enc-\d+$`)),
					resource.TestCheckNoResourceAttr("statusiq_component.web", "component_group_id"),
					resource.TestCheckResourceAttr("statusiq_component.web", "site24x7_automation", "false"),
					resource.TestCheckResourceAttr("statusiq_component.web", "email_automation", "false"),
					resource.TestCheckNoResourceAttr("statusiq_component.web", "automation_email"),
				),
			},
			{
				// Group membership is reported by the group once components reference it.
				RefreshState: true,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("statusiq_component_group.backend", "component_ids.#", "1"),
					resource.TestCheckTypeSetElemAttrPair("statusiq_component_group.backend", "component_ids.*", "statusiq_component.api", "id"),
				),
			},
			{
				ResourceName:      "statusiq_component.api",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: importID("statusiq_component.api", "status_page_id", "id"),
				// The address is only returned on create/update responses.
				ImportStateVerifyIgnore: []string{"automation_email"},
			},
			{
				// Move components between groups and disable automations.
				Config: base + `
resource "statusiq_component" "api" {
  status_page_id = statusiq_status_page.test.id
  name           = "Public API"
  description    = "REST API"
}

resource "statusiq_component" "web" {
  status_page_id     = statusiq_status_page.test.id
  component_group_id = statusiq_component_group.backend.id
  name               = "Website"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckNoResourceAttr("statusiq_component.api", "component_group_id"),
					resource.TestCheckResourceAttr("statusiq_component.api", "site24x7_automation", "false"),
					resource.TestCheckResourceAttr("statusiq_component.api", "email_automation", "false"),
					resource.TestCheckNoResourceAttr("statusiq_component.api", "automation_email"),
					resource.TestCheckResourceAttrPair("statusiq_component.web", "component_group_id", "statusiq_component_group.backend", "id"),
				),
			},
		},
		CheckDestroy: func(_ *terraform.State) error {
			if n := len(fake.pages) + len(fake.comps) + len(fake.groups); n != 0 {
				return fmt.Errorf("%d objects left after destroy", n)
			}
			return nil
		},
	})
}

func TestComponentGroupDeleteKeepsComponents(t *testing.T) {
	fake, srv := newFakeStatusIQ(t)
	cfg := providerBlock(srv.URL) + `
resource "statusiq_status_page" "test" {
  name = "Acme Status"
}

resource "statusiq_component" "api" {
  status_page_id = statusiq_status_page.test.id
  name           = "Public API"
}
`
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: cfg + `
resource "statusiq_component_group" "g" {
  status_page_id = statusiq_status_page.test.id
  name           = "Group"
}
`,
			},
			{
				Config: cfg,
				Check: func(_ *terraform.State) error {
					if len(fake.groups) != 0 || len(fake.comps) != 1 {
						return fmt.Errorf("unexpected objects: %d groups, %d components", len(fake.groups), len(fake.comps))
					}
					if fake.lastDeleteComponents != "false" {
						return fmt.Errorf("expected delete_components=false, got %q", fake.lastDeleteComponents)
					}
					return nil
				},
			},
		},
	})
}
