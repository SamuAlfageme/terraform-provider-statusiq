package client

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
)

// AutomationInput toggles a status update automation on a component.
type AutomationInput struct {
	AutomateID    int  `json:"automate_id"`
	AddAutomation bool `json:"add_automation"`
}

// AutomationInfo is a status update automation as returned by the API.
type AutomationInfo struct {
	AutomateID      FlexInt `json:"automate_id"`
	AddAutomation   *bool   `json:"add_automation,omitempty"`
	AutomateEmailID string  `json:"automate_emailid,omitempty"`
	// Site24x7 monitor feeding the component (undocumented, set by the Site24x7 import).
	Site24x7MonitorID   FlexString `json:"site24x7_monitor_id,omitempty"`
	Site24x7MonitorName string     `json:"site24x7_monitor_name,omitempty"`
	Site24x7MonitorType string     `json:"site24x7_monitor_type,omitempty"`
}

// ComponentInput is the request body for creating or updating a component.
type ComponentInput struct {
	DisplayName      string            `json:"display_name"`
	Description      *string           `json:"desc,omitempty"`
	ComponentGroupID *string           `json:"componentgroup_id,omitempty"`
	Automations      []AutomationInput `json:"status_update_automation_info,omitempty"`
}

// Component is a StatusIQ component as returned by the API.
type Component struct {
	ID               FlexString       `json:"component_id"`
	StatusPageID     FlexString       `json:"statuspage_id"`
	ComponentGroupID FlexString       `json:"componentgroup_id"`
	DisplayName      string           `json:"display_name"`
	Description      string           `json:"desc"`
	Permalink        string           `json:"co_permalink"`
	EncID            string           `json:"enc_component_id"`
	Status           FlexInt          `json:"component_status"`
	Automations      []AutomationInfo `json:"status_update_automation_info"`
}

func componentsPath(statusPageID string) string {
	return "/statuspages/" + url.PathEscape(statusPageID) + "/components"
}

func (c *Client) CreateComponent(ctx context.Context, statusPageID string, in ComponentInput) (*Component, error) {
	var out Component
	if err := c.Do(ctx, http.MethodPost, componentsPath(statusPageID), nil, in, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) GetComponent(ctx context.Context, statusPageID, id string) (*Component, error) {
	var out Component
	if err := c.Do(ctx, http.MethodGet, componentsPath(statusPageID)+"/"+url.PathEscape(id), nil, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) UpdateComponent(ctx context.Context, statusPageID, id string, in ComponentInput) (*Component, error) {
	var out Component
	if err := c.Do(ctx, http.MethodPut, componentsPath(statusPageID)+"/"+url.PathEscape(id), nil, in, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) DeleteComponent(ctx context.Context, statusPageID, id string) error {
	return c.Do(ctx, http.MethodDelete, componentsPath(statusPageID)+"/"+url.PathEscape(id), nil, nil, nil)
}

func (c *Client) ListComponents(ctx context.Context, statusPageID string) ([]Component, error) {
	var out []Component
	if err := c.Do(ctx, http.MethodGet, componentsPath(statusPageID), nil, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ComponentGroupInput is the request body for creating or updating a component group.
type ComponentGroupInput struct {
	DisplayName string  `json:"componentgroup_display_name"`
	Description *string `json:"componentgroup_desc,omitempty"`
}

// ComponentGroup is a StatusIQ component group as returned by the API.
type ComponentGroup struct {
	ID           FlexString   `json:"componentgroup_id"`
	StatusPageID FlexString   `json:"statuspage_id"`
	DisplayName  string       `json:"componentgroup_display_name"`
	Description  string       `json:"componentgroup_desc"`
	EncID        string       `json:"enc_componentgroup_id"`
	Components   []FlexString `json:"componentgroup_components"`
	// Site24x7 monitor group the component group was imported from (undocumented).
	Site24x7MonitorGroupID FlexString `json:"site24x7_monitor_group_id"`
}

func componentGroupsPath(statusPageID string) string {
	return "/statuspages/" + url.PathEscape(statusPageID) + "/component_groups"
}

func (c *Client) CreateComponentGroup(ctx context.Context, statusPageID string, in ComponentGroupInput) (*ComponentGroup, error) {
	var out ComponentGroup
	if err := c.Do(ctx, http.MethodPost, componentGroupsPath(statusPageID), nil, in, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) GetComponentGroup(ctx context.Context, statusPageID, id string) (*ComponentGroup, error) {
	var out ComponentGroup
	if err := c.Do(ctx, http.MethodGet, componentGroupsPath(statusPageID)+"/"+url.PathEscape(id), nil, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) UpdateComponentGroup(ctx context.Context, statusPageID, id string, in ComponentGroupInput) (*ComponentGroup, error) {
	var out ComponentGroup
	if err := c.Do(ctx, http.MethodPut, componentGroupsPath(statusPageID)+"/"+url.PathEscape(id), nil, in, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteComponentGroup deletes a group. When deleteComponents is false, member
// components are kept and only unassociated from the group.
func (c *Client) DeleteComponentGroup(ctx context.Context, statusPageID, id string, deleteComponents bool) error {
	q := url.Values{"delete_components": {strconv.FormatBool(deleteComponents)}}
	return c.Do(ctx, http.MethodDelete, componentGroupsPath(statusPageID)+"/"+url.PathEscape(id), q, nil, nil)
}

func (c *Client) ListComponentGroups(ctx context.Context, statusPageID string) ([]ComponentGroup, error) {
	var out []ComponentGroup
	if err := c.Do(ctx, http.MethodGet, componentGroupsPath(statusPageID), nil, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}
