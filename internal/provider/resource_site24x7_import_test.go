package provider

import (
	"fmt"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func fastSite24x7ImportPolling(t *testing.T) {
	old := site24x7ImportPollInterval
	site24x7ImportPollInterval = 10 * time.Millisecond
	t.Cleanup(func() { site24x7ImportPollInterval = old })
}

func checkNothingImported(fake *fakeStatusIQ) func(*terraform.State) error {
	return func(_ *terraform.State) error {
		if len(fake.comps) != 0 || len(fake.groups) != 0 {
			return fmt.Errorf("%d components and %d component groups left after destroy", len(fake.comps), len(fake.groups))
		}
		return nil
	}
}

func TestSite24x7ImportResource_monitor(t *testing.T) {
	fastSite24x7ImportPolling(t)
	fake, srv := newFakeStatusIQ(t)

	page := providerBlock(srv.URL) + `
resource "statusiq_status_page" "test" {
  name = "Acme Status"
}
`
	monitor := func(id string) string {
		return page + fmt.Sprintf(`
resource "statusiq_site24x7_import" "api" {
  status_page_id = statusiq_status_page.test.id
  monitor_id     = %q
}
`, id)
	}

	var firstComponent string
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: monitor("5550001"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrWith("statusiq_site24x7_import.api", "id", func(v string) error {
						want := fake.lastImport["statuspage_id"].(string) + "/monitor/5550001"
						if v != want {
							return fmt.Errorf("id = %q, want %q", v, want)
						}
						return nil
					}),
					resource.TestCheckResourceAttr("statusiq_site24x7_import.api", "component_ids.#", "1"),
					resource.TestCheckNoResourceAttr("statusiq_site24x7_import.api", "component_group_id"),
					resource.TestCheckResourceAttr("statusiq_site24x7_import.api", "import_health_check", "false"),
					resource.TestCheckResourceAttr("statusiq_site24x7_import.api", "sync_with_monitor_group", "false"),
					resource.TestCheckResourceAttrWith("statusiq_site24x7_import.api", "component_ids.0", func(v string) error {
						firstComponent = v
						c, found := fake.comps[v]
						if !found || c["display_name"] != "API availability" {
							return fmt.Errorf("component %s was not imported from the monitor: %v", v, c)
						}
						return nil
					}),
					func(_ *terraform.State) error {
						if got := fmt.Sprint(fake.lastImport["s247_monitor_ids"]); got != "[5550001]" {
							return fmt.Errorf("s247_monitor_ids = %s", got)
						}
						if _, set := fake.lastImport["s247_monitor_group_ids"]; set {
							return fmt.Errorf("s247_monitor_group_ids should be omitted")
						}
						return nil
					},
				),
			},
			{
				ResourceName:            "statusiq_site24x7_import.api",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"import_health_check", "sync_with_monitor_group"},
			},
			{
				// Another monitor forces a replacement: the old component is deleted.
				Config: monitor("5550002"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("statusiq_site24x7_import.api", "monitor_id", "5550002"),
					resource.TestCheckResourceAttr("statusiq_site24x7_import.api", "component_ids.#", "1"),
					func(_ *terraform.State) error {
						if _, found := fake.comps[firstComponent]; found {
							return fmt.Errorf("component %s of the replaced import still exists", firstComponent)
						}
						return nil
					},
				),
			},
			{
				// Deleting the component out of band re-imports the monitor.
				PreConfig: func() {
					for id := range fake.comps {
						delete(fake.comps, id)
					}
				},
				Config: monitor("5550002"),
				Check:  resource.TestCheckResourceAttr("statusiq_site24x7_import.api", "component_ids.#", "1"),
			},
			{
				ResourceName:  "statusiq_site24x7_import.api",
				ImportState:   true,
				ImportStateId: "123/component/456",
				ExpectError:   mustRegexp(`Invalid import ID`),
			},
		},
		CheckDestroy: checkNothingImported(fake),
	})
}

func TestSite24x7ImportResource_monitorGroup(t *testing.T) {
	fastSite24x7ImportPolling(t)
	fake, srv := newFakeStatusIQ(t)

	page := providerBlock(srv.URL) + `
resource "statusiq_status_page" "test" {
  name = "Acme Status"
}
`
	config := page + `
resource "statusiq_site24x7_import" "platform" {
  status_page_id          = statusiq_status_page.test.id
  monitor_group_id        = "5559001"
  import_health_check     = true
  sync_with_monitor_group = true
}
`
	var groupID string
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("statusiq_site24x7_import.platform", "component_ids.#", "2"),
					resource.TestCheckResourceAttrWith("statusiq_site24x7_import.platform", "component_group_id", func(v string) error {
						groupID = v
						if g, found := fake.groups[v]; !found || g["componentgroup_display_name"] != "Platform" {
							return fmt.Errorf("component group %s was not imported from the monitor group: %v", v, g)
						}
						return nil
					}),
					func(_ *terraform.State) error {
						if got := fmt.Sprint(fake.lastImport["s247_monitor_group_ids"]); got != "[5559001]" {
							return fmt.Errorf("s247_monitor_group_ids = %s", got)
						}
						if fake.lastImport["import_monitor_group_health_check"] != true || fake.lastImport["sync_with_site24x7_monitor_group"] != true {
							return fmt.Errorf("import options not sent: %v", fake.lastImport)
						}
						return nil
					},
				),
			},
			{
				ResourceName:            "statusiq_site24x7_import.platform",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"import_health_check", "sync_with_monitor_group"},
			},
			{
				// Forget the resource, to adopt it again with an import block below.
				Config: page + `
removed {
  from = statusiq_site24x7_import.platform

  lifecycle {
    destroy = false
  }
}
`,
			},
			{
				// After an import the options are unknown: they are recorded without re-importing.
				Config: config + `
import {
  to = statusiq_site24x7_import.platform
  id = "${statusiq_status_page.test.id}/monitor_group/5559001"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("statusiq_site24x7_import.platform", "sync_with_monitor_group", "true"),
					resource.TestCheckResourceAttr("statusiq_site24x7_import.platform", "import_health_check", "true"),
					resource.TestCheckResourceAttrWith("statusiq_site24x7_import.platform", "component_group_id", func(v string) error {
						if v != groupID {
							return fmt.Errorf("component group was replaced: %s, want %s", v, groupID)
						}
						return nil
					}),
				),
			},
		},
		CheckDestroy: checkNothingImported(fake),
	})
}

func TestSite24x7ImportResource_errors(t *testing.T) {
	fastSite24x7ImportPolling(t)
	_, srv := newFakeStatusIQ(t)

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
resource "statusiq_site24x7_import" "bad" {
  status_page_id   = statusiq_status_page.test.id
  monitor_id       = "5550001"
  monitor_group_id = "5559001"
}
`,
				ExpectError: mustRegexp(`Invalid Attribute Combination`),
			},
			{
				Config: page + `
resource "statusiq_site24x7_import" "bad" {
  status_page_id = statusiq_status_page.test.id
}
`,
				ExpectError: mustRegexp(`Invalid Attribute Combination`),
			},
			{
				Config: page + `
resource "statusiq_site24x7_import" "bad" {
  status_page_id          = statusiq_status_page.test.id
  monitor_id              = "5550001"
  sync_with_monitor_group = true
}
`,
				ExpectError: mustRegexp(`Invalid Attribute Combination`),
			},
			{
				// Unknown IDs are accepted by the API but never show up.
				Config: page + `
resource "statusiq_site24x7_import" "bad" {
  status_page_id = statusiq_status_page.test.id
  monitor_id     = "404404"

  timeouts {
    create = "200ms"
  }
}
`,
				ExpectError: mustRegexp(`Timed out waiting for the Site24x7 import`),
			},
		},
	})
}
