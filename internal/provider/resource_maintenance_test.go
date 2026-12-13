package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// opsBase is a status page with two components, shared by the incident and
// maintenance tests.
func opsBase(url string) string {
	return providerBlock(url) + `
resource "statusiq_status_page" "test" {
  name = "Acme Status"
}

resource "statusiq_component" "api" {
  status_page_id = statusiq_status_page.test.id
  name           = "Public API"
}

resource "statusiq_component" "db" {
  status_page_id = statusiq_status_page.test.id
  name           = "Database"
}
`
}

func TestMaintenanceResource(t *testing.T) {
	fake, srv := newFakeStatusIQ(t)
	base := opsBase(srv.URL)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: base + `
resource "statusiq_maintenance" "bad" {
  status_page_id = statusiq_status_page.test.id
  title          = "Missing dates"
  frequency      = "once"
  start_time     = "06:00"
  end_time       = "08:00"
  components     = [statusiq_component.db.id]
}
`,
				ExpectError: mustRegexp(`"start_date" is required when frequency is "once"`),
			},
			{
				Config: base + `
resource "statusiq_maintenance" "bad" {
  status_page_id = statusiq_status_page.test.id
  title          = "Backwards"
  frequency      = "once"
  start_date     = "2026-12-20"
  start_time     = "08:00"
  end_date       = "2026-12-20"
  end_time       = "06:00"
  components     = [statusiq_component.db.id]
}
`,
				ExpectError: mustRegexp(`Maintenance ends before it starts`),
			},
			{
				Config: base + `
resource "statusiq_maintenance" "db_upgrade" {
  status_page_id = statusiq_status_page.test.id
  title          = "Database upgrade"
  description    = "The dashboard may be read-only for up to 30 minutes."
  frequency      = "once"
  timezone       = "Europe/Zurich"
  start_date     = "2026-12-20"
  start_time     = "06:00"
  end_date       = "2026-12-20"
  end_time       = "08:00"
  components     = [statusiq_component.db.id]
  notify_email   = ["now", "24h_before", "at_end"]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("statusiq_maintenance.db_upgrade", "id"),
					resource.TestCheckResourceAttr("statusiq_maintenance.db_upgrade", "status", "scheduled"),
					resource.TestCheckResourceAttr("statusiq_maintenance.db_upgrade", "begins_at", "2026-12-20T06:00:00+0000"),
					resource.TestCheckResourceAttr("statusiq_maintenance.db_upgrade", "notify_email.#", "3"),
					resource.TestCheckResourceAttr("statusiq_maintenance.db_upgrade", "notify_sms.#", "0"),
					resource.TestCheckTypeSetElemAttrPair("statusiq_maintenance.db_upgrade", "components.*", "statusiq_component.db", "id"),
					func(_ *terraform.State) error {
						for _, m := range fake.maintenances {
							pref := m["maintenance_notify_pref"].(map[string]any)
							if pref["mnp_1"] != true || pref["mnp_41"] != true || pref["mnp_21"] != true || pref["mnp_11"] != false || pref["mnp_2"] != false {
								return fmt.Errorf("unexpected notification preferences %v", pref)
							}
							if m["maintenance_freq_id"] != float64(3) {
								return fmt.Errorf("unexpected frequency %v", m["maintenance_freq_id"])
							}
						}
						return nil
					},
				),
			},
			{
				ResourceName:      "statusiq_maintenance.db_upgrade",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: importID("statusiq_maintenance.db_upgrade", "status_page_id", "id"),
			},
			{
				Config: base + `
resource "statusiq_maintenance" "db_upgrade" {
  status_page_id = statusiq_status_page.test.id
  title          = "Weekly database patching"
  frequency      = "weekly"
  start_day      = "sunday"
  start_time     = "02:00"
  end_day        = "sunday"
  end_time       = "03:00"
  components     = [statusiq_component.db.id, statusiq_component.api.id]
  notify_sms     = ["1h_before"]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("statusiq_maintenance.db_upgrade", "title", "Weekly database patching"),
					resource.TestCheckResourceAttr("statusiq_maintenance.db_upgrade", "frequency", "weekly"),
					resource.TestCheckResourceAttr("statusiq_maintenance.db_upgrade", "start_day", "sunday"),
					resource.TestCheckNoResourceAttr("statusiq_maintenance.db_upgrade", "start_date"),
					resource.TestCheckResourceAttr("statusiq_maintenance.db_upgrade", "components.#", "2"),
					resource.TestCheckResourceAttr("statusiq_maintenance.db_upgrade", "notify_email.#", "0"),
					resource.TestCheckResourceAttr("statusiq_maintenance.db_upgrade", "notify_sms.0", "1h_before"),
				),
			},
			{
				Config: base + `
resource "statusiq_maintenance" "db_upgrade" {
  status_page_id   = statusiq_status_page.test.id
  title            = "Monthly failover test"
  frequency        = "monthly_by_day"
  week_of_month    = 1
  start_day        = "saturday"
  start_time       = "22:00"
  duration_minutes = 90
  components       = [statusiq_component.db.id]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("statusiq_maintenance.db_upgrade", "week_of_month", "1"),
					resource.TestCheckResourceAttr("statusiq_maintenance.db_upgrade", "duration_minutes", "90"),
					resource.TestCheckNoResourceAttr("statusiq_maintenance.db_upgrade", "end_time"),
				),
			},
		},
		CheckDestroy: func(_ *terraform.State) error {
			if len(fake.maintenances) != 0 {
				return fmt.Errorf("%d maintenance windows left after destroy", len(fake.maintenances))
			}
			return nil
		},
	})
}
