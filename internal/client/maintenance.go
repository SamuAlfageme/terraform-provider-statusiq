package client

import (
	"context"
	"net/http"
	"net/url"
)

// MaintenanceFrequencies maps the readable frequency names used in the schema
// to their IDs (see "Schedule Maintenance Frequency" in the API constants).
var MaintenanceFrequencies = map[string]int{
	"daily":           1,
	"weekly":          2,
	"once":            3,
	"monthly_by_date": 5,
	"monthly_by_day":  6,
}

// Weekdays maps day names to the API "Day Constants".
var Weekdays = map[string]int{
	"sunday": 0, "monday": 1, "tuesday": 2, "wednesday": 3, "thursday": 4, "friday": 5, "saturday": 6,
}

// MaintenanceStatuses maps the API "Maintenance Status" codes to readable names.
var MaintenanceStatuses = map[string]string{
	"D": "deactivated",
	"V": "scheduled",
	"I": "in_progress",
	"C": "completed",
}

// MaintenanceNotifyKeys maps readable notification moments to the
// maintenance_notify_pref keys for email and SMS subscribers.
var MaintenanceNotifyKeys = map[string][2]string{
	"now":        {"mnp_1", "mnp_2"},
	"at_start":   {"mnp_11", "mnp_12"},
	"at_end":     {"mnp_21", "mnp_22"},
	"1h_before":  {"mnp_31", "mnp_32"},
	"24h_before": {"mnp_41", "mnp_42"},
}

// MaintenanceFreqInfo holds the schedule of a maintenance window. Which
// fields are needed depends on the frequency.
type MaintenanceFreqInfo struct {
	StartDate        string `json:"start_date,omitempty"`
	EndDate          string `json:"end_date,omitempty"`
	StartTime        string `json:"start_time,omitempty"`
	EndTime          string `json:"end_time,omitempty"`
	MonthlyStartDate *int   `json:"monthly_start_date,omitempty"`
	StartWeek        *int   `json:"start_week,omitempty"`
	Duration         *int   `json:"duration,omitempty"`
	StartDay         *int   `json:"start_day,omitempty"`
	EndDay           *int   `json:"end_day,omitempty"`
}

// MaintenanceFreqInfoOut is MaintenanceFreqInfo as returned by the API, which
// may encode numbers as strings.
type MaintenanceFreqInfoOut struct {
	StartDate        string   `json:"start_date"`
	EndDate          string   `json:"end_date"`
	StartTime        string   `json:"start_time"`
	EndTime          string   `json:"end_time"`
	MonthlyStartDate *FlexInt `json:"monthly_start_date"`
	StartWeek        *FlexInt `json:"start_week"`
	Duration         *FlexInt `json:"duration"`
	StartDay         *FlexInt `json:"start_day"`
	EndDay           *FlexInt `json:"end_day"`
}

// MaintenanceInput is the request body for scheduling or updating a maintenance window.
type MaintenanceInput struct {
	Title              string              `json:"maintenance_title"`
	Description        *string             `json:"maintenance_desc,omitempty"`
	FrequencyID        int                 `json:"maintenance_freq_id"`
	FreqInfo           MaintenanceFreqInfo `json:"maintenance_freq_info"`
	NotifyPref         map[string]bool     `json:"maintenance_notify_pref"`
	Timezone           string              `json:"timezone,omitempty"`
	AffectedComponents []string            `json:"maintenance_affected_components"`
}

// Maintenance is a StatusIQ maintenance window as returned by the API.
type Maintenance struct {
	ID                 FlexString             `json:"maintenance_id"`
	StatusPageID       FlexString             `json:"statuspage_id"`
	Title              string                 `json:"maintenance_title"`
	Description        string                 `json:"maintenance_desc"`
	BeginsAt           string                 `json:"maintenance_will_begin_at"`
	EndsAt             string                 `json:"maintenance_will_end_at"`
	FrequencyID        FlexInt                `json:"maintenance_freq_id"`
	FreqInfo           MaintenanceFreqInfoOut `json:"maintenance_freq_info"`
	NotifyPref         map[string]bool        `json:"maintenance_notify_pref"`
	Timezone           string                 `json:"timezone"`
	Status             string                 `json:"maintenance_status"`
	AffectedComponents []IncidentComponent    `json:"maintenance_affected_components"`
}

func maintenancePath(statusPageID string) string {
	return "/statuspages/" + url.PathEscape(statusPageID) + "/maintenance"
}

func (c *Client) CreateMaintenance(ctx context.Context, statusPageID string, in MaintenanceInput) (*Maintenance, error) {
	var out Maintenance
	if err := c.Do(ctx, http.MethodPost, maintenancePath(statusPageID), nil, in, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) GetMaintenance(ctx context.Context, statusPageID, id string) (*Maintenance, error) {
	var out Maintenance
	if err := c.Do(ctx, http.MethodGet, maintenancePath(statusPageID)+"/"+url.PathEscape(id), nil, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) UpdateMaintenance(ctx context.Context, statusPageID, id string, in MaintenanceInput) (*Maintenance, error) {
	var out Maintenance
	if err := c.Do(ctx, http.MethodPut, maintenancePath(statusPageID)+"/"+url.PathEscape(id), nil, in, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) DeleteMaintenance(ctx context.Context, statusPageID, id string) error {
	return c.Do(ctx, http.MethodDelete, maintenancePath(statusPageID)+"/"+url.PathEscape(id), nil, nil, nil)
}
