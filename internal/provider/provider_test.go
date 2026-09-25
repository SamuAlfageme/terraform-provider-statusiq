package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

var testProviderFactories = map[string]func() (tfprotov6.ProviderServer, error){
	"statusiq": providerserver.NewProtocol6WithError(New("test")()),
}

// providerBlock configures the provider against a fake API server.
func providerBlock(url string) string {
	return fmt.Sprintf(`
provider "statusiq" {
  api_base_url      = "%[1]s/sp/api"
  accounts_base_url = "%[1]s"
  client_id         = "cid"
  client_secret     = "secret"
  refresh_token     = "refresh"
}
`, url)
}

func TestProviderRequiresCredentials(t *testing.T) {
	t.Setenv("STATUSIQ_CLIENT_ID", "")
	t.Setenv("STATUSIQ_CLIENT_SECRET", "")
	t.Setenv("STATUSIQ_REFRESH_TOKEN", "")
	t.Setenv("STATUSIQ_ACCESS_TOKEN", "")
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
provider "statusiq" {}

data "statusiq_status_page" "x" {
  id = "1"
}
`,
				ExpectError: mustRegexp(`Invalid StatusIQ provider configuration`),
			},
		},
	})
}

// importID builds an import identifier by joining attributes of a resource with "/".
func importID(name string, attrs ...string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return "", fmt.Errorf("resource %s not found", name)
		}
		id := ""
		for i, a := range attrs {
			if i > 0 {
				id += "/"
			}
			id += rs.Primary.Attributes[a]
		}
		return id, nil
	}
}
