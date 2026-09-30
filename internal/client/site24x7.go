package client

import (
	"context"
	"net/http"
)

// Site24x7ImportInput is the request body of the undocumented
// "Import resources from Site24x7" endpoint used by the StatusIQ web client.
// Either MonitorIDs or MonitorGroupIDs is set.
type Site24x7ImportInput struct {
	StatusPageID    string   `json:"statuspage_id"`
	MonitorIDs      []string `json:"s247_monitor_ids,omitempty"`
	MonitorGroupIDs []string `json:"s247_monitor_group_ids,omitempty"`
	// ImportHealthCheck mirrors "Import health check status of monitor groups".
	ImportHealthCheck bool `json:"import_monitor_group_health_check"`
	// SyncWithMonitorGroup mirrors "Sync Monitor Group with Component Group".
	SyncWithMonitorGroup bool `json:"sync_with_site24x7_monitor_group"`
}

// ImportSite24x7Resources starts importing Site24x7 monitors or monitor groups
// into a status page as components or component groups.
//
// The endpoint is undocumented and asynchronous: it answers 201 with only a
// message, and the components show up later. It is idempotent: importing a
// monitor that is already on the page adds nothing. The OAuth token needs the
// Site24x7.Admin.Read scope on top of the StatusIQ ones.
func (c *Client) ImportSite24x7Resources(ctx context.Context, in Site24x7ImportInput) error {
	return c.Do(ctx, http.MethodPost, "/site24x7_resources_migration", nil, in, nil)
}
