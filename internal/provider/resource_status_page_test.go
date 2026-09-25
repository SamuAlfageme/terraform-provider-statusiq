package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestStatusPageResource(t *testing.T) {
	_, srv := newFakeStatusIQ(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: providerBlock(srv.URL) + `
resource "statusiq_status_page" "test" {
  name          = "Acme Status"
  description   = "Real-time status of Acme services."
  website_url   = "https://acme.example"
  support_email = "support@acme.example"

  footer = {
    content    = "** Acme **"
    text_align = "center"
  }
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("statusiq_status_page.test", "id"),
					resource.TestCheckResourceAttr("statusiq_status_page.test", "name", "Acme Status"),
					resource.TestCheckResourceAttr("statusiq_status_page.test", "company_name", "Default Company"),
					resource.TestCheckResourceAttr("statusiq_status_page.test", "footer.content", "** Acme **"),
					resource.TestCheckResourceAttr("statusiq_status_page.test", "footer.text_align", "center"),
					resource.TestCheckNoResourceAttr("statusiq_status_page.test", "footer.color"),
					resource.TestMatchResourceAttr("statusiq_status_page.test", "url", mustRegexp(`^http://127\.0\.0\.1:\d+/sp/pv/enc-\d+$`)),
				),
			},
			{
				Config: providerBlock(srv.URL) + `
resource "statusiq_status_page" "test" {
  name         = "Acme Status v2"
  description  = ""
  company_name = "Acme Inc."
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("statusiq_status_page.test", "name", "Acme Status v2"),
					resource.TestCheckResourceAttr("statusiq_status_page.test", "description", ""),
					resource.TestCheckResourceAttr("statusiq_status_page.test", "company_name", "Acme Inc."),
					resource.TestCheckResourceAttr("statusiq_status_page.test", "website_url", "https://acme.example"),
					resource.TestCheckNoResourceAttr("statusiq_status_page.test", "footer"),
				),
			},
			{
				ResourceName:      "statusiq_status_page.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: providerBlock(srv.URL) + `
resource "statusiq_status_page" "test" {
  name         = "Acme Status v2"
  description  = ""
  company_name = "Acme Inc."
}

data "statusiq_status_page" "by_name" {
  name = statusiq_status_page.test.name
}

data "statusiq_status_page" "by_id" {
  id = statusiq_status_page.test.id
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("data.statusiq_status_page.by_name", "id", "statusiq_status_page.test", "id"),
					resource.TestCheckResourceAttrPair("data.statusiq_status_page.by_name", "url", "statusiq_status_page.test", "url"),
					resource.TestCheckResourceAttrPair("data.statusiq_status_page.by_id", "name", "statusiq_status_page.test", "name"),
				),
			},
			{
				Config: providerBlock(srv.URL) + `
data "statusiq_status_page" "missing" {
  name = "does not exist"
}
`,
				ExpectError: mustRegexp(`Status page not found`),
			},
		},
	})
}

func TestStatusPageDeleteUnsupported(t *testing.T) {
	fake, srv := newFakeStatusIQ(t)
	fake.allowPageDelete = false

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		CheckDestroy: func(_ *terraform.State) error {
			if len(fake.pages) != 1 {
				return fmt.Errorf("expected the page to survive destroy, got %d pages", len(fake.pages))
			}
			return nil
		},
		Steps: []resource.TestStep{
			{
				Config: providerBlock(srv.URL) + `
resource "statusiq_status_page" "test" {
  name = "Undeletable"
}
`,
			},
		},
	})
}
