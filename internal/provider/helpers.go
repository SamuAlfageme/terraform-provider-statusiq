package provider

import (
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/SamuAlfageme/terraform-provider-statusiq/internal/client"
)

// clientFromProviderData extracts the API client handed over by Configure.
func clientFromProviderData(data any, diags *diag.Diagnostics) *client.Client {
	if data == nil {
		// Provider not configured yet (e.g. during validation).
		return nil
	}
	c, ok := data.(*client.Client)
	if !ok {
		diags.AddError("Unexpected provider data type", fmt.Sprintf("Expected *client.Client, got %T. Please report this issue to the provider developers.", data))
		return nil
	}
	return c
}

// optString returns a pointer to the value, or nil when null/unknown.
func optString(v types.String) *string {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	s := v.ValueString()
	return &s
}

// stringOrNull maps an empty API string to null.
func stringOrNull(s string) types.String {
	if s == "" {
		return types.StringNull()
	}
	return types.StringValue(s)
}

// splitImportID splits "a/b" import identifiers.
func splitImportID(id string, parts int, format string) ([]string, error) {
	p := strings.Split(id, "/")
	if len(p) != parts {
		return nil, fmt.Errorf("unexpected import identifier %q, expected format %s", id, format)
	}
	for _, s := range p {
		if s == "" {
			return nil, fmt.Errorf("unexpected import identifier %q, expected format %s", id, format)
		}
	}
	return p, nil
}
