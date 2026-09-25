package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestComponentGroupResource(t *testing.T) {
	fake, srv := newFakeStatusIQ(t)

	page := providerBlock(srv.URL) + `
resource "statusiq_status_page" "test" {
  name = "Acme Status"
}
`
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: page + `
resource "statusiq_component_group" "backend" {
  status_page_id = statusiq_status_page.test.id
  name           = "Backend"
  description    = "APIs and workers"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("statusiq_component_group.backend", "id"),
					resource.TestCheckResourceAttrPair("statusiq_component_group.backend", "status_page_id", "statusiq_status_page.test", "id"),
					// The create endpoint ignores the description; the provider sets it with a follow-up update.
					resource.TestCheckResourceAttr("statusiq_component_group.backend", "description", "APIs and workers"),
					resource.TestCheckResourceAttr("statusiq_component_group.backend", "delete_components_on_destroy", "false"),
					resource.TestCheckResourceAttr("statusiq_component_group.backend", "component_ids.#", "0"),
				),
			},
			{
				ResourceName:            "statusiq_component_group.backend",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateIdFunc:       importID("statusiq_component_group.backend", "status_page_id", "id"),
				ImportStateVerifyIgnore: []string{"delete_components_on_destroy"},
			},
			{
				Config: page + `
resource "statusiq_component_group" "backend" {
  status_page_id = statusiq_status_page.test.id
  name           = "Backend services"
  description    = ""
}

data "statusiq_component_group" "by_name" {
  status_page_id = statusiq_status_page.test.id
  name           = statusiq_component_group.backend.name
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("statusiq_component_group.backend", "name", "Backend services"),
					resource.TestCheckResourceAttr("statusiq_component_group.backend", "description", ""),
					resource.TestCheckResourceAttrPair("data.statusiq_component_group.by_name", "id", "statusiq_component_group.backend", "id"),
				),
			},
			{
				ResourceName:  "statusiq_component_group.backend",
				ImportState:   true,
				ImportStateId: "only-one-part",
				ExpectError:   mustRegexp(`Invalid import ID`),
			},
		},
		CheckDestroy: func(_ *terraform.State) error {
			if len(fake.groups) != 0 {
				return fmt.Errorf("%d component groups left after destroy", len(fake.groups))
			}
			return nil
		},
	})
}
