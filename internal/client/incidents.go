package client

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
)

// Incident states (see "Incident State" in the API constants).
const (
	IncidentStateAcknowledged  = 10
	IncidentStateInvestigating = 11
	IncidentStateIdentified    = 12
	IncidentStateObserving     = 13
	IncidentStateResolved      = 14
)

// IncidentStates maps the readable state names used in the schema to their IDs.
var IncidentStates = map[string]int{
	"acknowledged":  IncidentStateAcknowledged,
	"investigating": IncidentStateInvestigating,
	"identified":    IncidentStateIdentified,
	"observing":     IncidentStateObserving,
	"resolved":      IncidentStateResolved,
}

// IncidentSeverities maps the readable severity names used in the schema to
// their IDs. They reuse the component status constants.
var IncidentSeverities = map[string]int{
	"degraded_performance": ComponentStatusDegradedPerformance,
	"partial_outage":       ComponentStatusPartialOutage,
	"major_outage":         ComponentStatusMajorOutage,
}

// NameForID returns the key of m whose value is id, or "" when none matches.
func NameForID(m map[string]int, id int) string {
	for k, v := range m {
		if v == id {
			return k
		}
	}
	return ""
}

// IncidentInput is the request body for creating or updating an active incident.
type IncidentInput struct {
	Title              string   `json:"incident_title"`
	Description        *string  `json:"incident_desc,omitempty"`
	StartTime          string   `json:"incident_start_time"`
	Timezone           string   `json:"timezone,omitempty"`
	SeverityID         int      `json:"incident_severity_id"`
	StatusID           *int     `json:"incident_status_id,omitempty"`
	AffectedComponents []string `json:"incident_affected_components"`
	NotifyEmail        *bool    `json:"notify_email_subscribers,omitempty"`
	NotifySMS          *bool    `json:"notify_sms_subscribers,omitempty"`
}

// IncidentStatusUpdateInput is the request body for posting or editing an
// incident status update (the "state progress" of an incident).
type IncidentStatusUpdateInput struct {
	StatusID    int    `json:"incident_status_id"`
	Description string `json:"incident_status_desc"`
	UpdateTime  string `json:"update_time"`
	Timezone    string `json:"timezone,omitempty"`
	IsPrivate   *bool  `json:"is_private,omitempty"`
	NotifyEmail *bool  `json:"notify_email_subscribers,omitempty"`
	NotifySMS   *bool  `json:"notify_sms_subscribers,omitempty"`
}

// IncidentComponent is a component affected by an incident or maintenance.
type IncidentComponent struct {
	ComponentID  FlexString `json:"component_id"`
	DisplayName  string     `json:"display_name"`
	StatusPageID FlexString `json:"statuspage_id"`
}

// IncidentStatusUpdate is one status update of an incident as returned by the API.
type IncidentStatusUpdate struct {
	ID          string  `json:"enc_inc_state_progress_id"`
	Description string  `json:"incident_status_desc"`
	StatusID    FlexInt `json:"incident_status_id"`
	Status      string  `json:"incident_status"`
	UpdatedAt   string  `json:"status_updated_at"`
}

// Incident is a StatusIQ incident as returned by the API.
type Incident struct {
	ID                 FlexString             `json:"incident_id"`
	StatusPageID       FlexString             `json:"statuspage_id"`
	Title              string                 `json:"incident_title"`
	Description        string                 `json:"incident_desc"`
	EncID              string                 `json:"enc_inc_id"`
	Type               FlexInt                `json:"incident_type"`
	SeverityID         FlexInt                `json:"incident_severity_id"`
	BeganAt            string                 `json:"incident_began_at"`
	EndedAt            string                 `json:"incident_ended_at"`
	AffectedComponents []IncidentComponent    `json:"incident_affected_components"`
	StatusUpdates      []IncidentStatusUpdate `json:"incident_status_updates"`
}

func incidentsPath(statusPageID, list string) string {
	return "/statuspages/" + url.PathEscape(statusPageID) + "/incidents/" + list
}

func incidentPath(statusPageID, list, id string) string {
	return incidentsPath(statusPageID, list) + "/" + url.PathEscape(id)
}

// startDateQuery builds the start_date query that locates a resolved incident.
// startTime is "yyyy-MM-dd HH:mm[:ss]"; the API expects "yyyy-MM-dd HH:mm".
func startDateQuery(startTime string) url.Values {
	if len(startTime) > 16 {
		startTime = startTime[:16]
	}
	return url.Values{"start_date": {startTime}}
}

func (c *Client) CreateIncident(ctx context.Context, statusPageID string, in IncidentInput) (*Incident, error) {
	var out Incident
	if err := c.Do(ctx, http.MethodPost, incidentsPath(statusPageID, "active"), nil, in, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// GetActiveIncident returns an incident that has not been resolved yet.
func (c *Client) GetActiveIncident(ctx context.Context, statusPageID, id string) (*Incident, error) {
	var out Incident
	if err := c.Do(ctx, http.MethodGet, incidentPath(statusPageID, "active", id), nil, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// GetResolvedIncident returns a resolved incident. The API locates resolved
// incidents by their start time as well as their ID.
func (c *Client) GetResolvedIncident(ctx context.Context, statusPageID, id, startTime string) (*Incident, error) {
	var out Incident
	if err := c.Do(ctx, http.MethodGet, incidentPath(statusPageID, "resolved", id), startDateQuery(startTime), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateIncident edits the title, start time, severity or components of an
// incident. resolved selects the resolved-incidents endpoint.
func (c *Client) UpdateIncident(ctx context.Context, statusPageID, id string, resolved bool, in IncidentInput) (*Incident, error) {
	list := "active"
	if resolved {
		list = "resolved"
	}
	var out Incident
	if err := c.Do(ctx, http.MethodPut, incidentPath(statusPageID, list, id), nil, in, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteIncident deletes an incident. For active incidents, the affected
// components can be set back to operational.
func (c *Client) DeleteIncident(ctx context.Context, statusPageID, id string, resolved bool, startTime string, componentsOperational bool) error {
	if resolved {
		return c.Do(ctx, http.MethodDelete, incidentPath(statusPageID, "resolved", id), startDateQuery(startTime), nil, nil)
	}
	q := url.Values{"update_components_status_to_operational": {strconv.FormatBool(componentsOperational)}}
	return c.Do(ctx, http.MethodDelete, incidentPath(statusPageID, "active", id), q, nil, nil)
}

// AddIncidentStatusUpdate posts a new status update on an active incident and
// returns the whole incident.
func (c *Client) AddIncidentStatusUpdate(ctx context.Context, statusPageID, incidentID string, in IncidentStatusUpdateInput) (*Incident, error) {
	var out Incident
	if err := c.Do(ctx, http.MethodPost, incidentPath(statusPageID, "active", incidentID)+"/incident_status_updates", nil, in, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateIncidentStatusUpdate edits a posted status update.
func (c *Client) UpdateIncidentStatusUpdate(ctx context.Context, statusPageID, incidentID string, resolved bool, updateID string, in IncidentStatusUpdateInput) (*IncidentStatusUpdate, error) {
	list := "active"
	if resolved {
		list = "resolved"
	}
	var out IncidentStatusUpdate
	p := incidentPath(statusPageID, list, incidentID) + "/incident_status_updates/" + url.PathEscape(updateID)
	if err := c.Do(ctx, http.MethodPut, p, nil, in, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// PostmortemInput is the request body for writing an incident postmortem.
type PostmortemInput struct {
	Body              string `json:"body"`
	IncidentStartTime string `json:"incident_start_time"`
	Publish           bool   `json:"publish"`
	NotifyEmail       *bool  `json:"notify_email_subscribers,omitempty"`
	NotifySMS         *bool  `json:"notify_sms_subscribers,omitempty"`
}

// Postmortem is the postmortem of a resolved incident.
type Postmortem struct {
	Body        string `json:"body"`
	PublishedAt string `json:"published_at"`
	UpdatedAt   string `json:"updated_at"`
}

func postmortemPath(statusPageID, incidentID string) string {
	return incidentPath(statusPageID, "resolved", incidentID) + "/postmortem"
}

func (c *Client) GetPostmortem(ctx context.Context, statusPageID, incidentID, startTime string) (*Postmortem, error) {
	var out Postmortem
	if err := c.Do(ctx, http.MethodGet, postmortemPath(statusPageID, incidentID), startDateQuery(startTime), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// PutPostmortem creates or replaces the postmortem of a resolved incident.
func (c *Client) PutPostmortem(ctx context.Context, statusPageID, incidentID string, in PostmortemInput) (*Postmortem, error) {
	var out Postmortem
	if len(in.IncidentStartTime) > 16 {
		in.IncidentStartTime = in.IncidentStartTime[:16]
	}
	if err := c.Do(ctx, http.MethodPut, postmortemPath(statusPageID, incidentID), nil, in, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) DeletePostmortem(ctx context.Context, statusPageID, incidentID, startTime string) error {
	return c.Do(ctx, http.MethodDelete, postmortemPath(statusPageID, incidentID), startDateQuery(startTime), nil, nil)
}
