package client

import (
	"context"
	"net/http"
	"net/url"
)

// Footer is the status page footer configuration.
type Footer struct {
	Content string       `json:"content"`
	Style   *FooterStyle `json:"style,omitempty"`
}

// FooterStyle is the CSS-like style applied to the footer.
type FooterStyle struct {
	BackgroundColor string `json:"background-color,omitempty"`
	Color           string `json:"color,omitempty"`
	TextAlign       string `json:"text-align,omitempty"`
}

// StatusPageInput is the request body for creating or updating a status page.
// Nil pointers are omitted from the request.
type StatusPageInput struct {
	DisplayName             string  `json:"statuspage_display_name"`
	Description             *string `json:"statuspage_desc,omitempty"`
	CompanyName             *string `json:"company_name,omitempty"`
	WebsiteURL              *string `json:"website_url,omitempty"`
	NotificationFromEmailID *string `json:"notification_from_email_id,omitempty"`
	SupportEmailID          *string `json:"support_email_id,omitempty"`
	Footer                  *Footer `json:"footer,omitempty"`
}

// StatusPage is a StatusIQ status page as returned by the API.
type StatusPage struct {
	ID                      FlexString `json:"statuspage_id"`
	DisplayName             string     `json:"statuspage_display_name"`
	Description             string     `json:"statuspage_desc"`
	CompanyName             string     `json:"company_name"`
	WebsiteURL              string     `json:"website_url"`
	EncID                   string     `json:"enc_statuspage_id"`
	Permalink               string     `json:"sp_permalink"`
	RSSPermalink            string     `json:"sp_rss_permalink"`
	NotificationFromEmailID string     `json:"notification_from_email_id"`
	SupportEmailID          string     `json:"support_email_id"`
	Footer                  *Footer    `json:"footer"`
}

func (c *Client) CreateStatusPage(ctx context.Context, in StatusPageInput) (*StatusPage, error) {
	var out StatusPage
	if err := c.Do(ctx, http.MethodPost, "/statuspages", nil, in, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) GetStatusPage(ctx context.Context, id string) (*StatusPage, error) {
	var out StatusPage
	if err := c.Do(ctx, http.MethodGet, "/statuspages/"+url.PathEscape(id), nil, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) UpdateStatusPage(ctx context.Context, id string, in StatusPageInput) (*StatusPage, error) {
	var out StatusPage
	if err := c.Do(ctx, http.MethodPut, "/statuspages/"+url.PathEscape(id), nil, in, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteStatusPage deletes a status page. Note: this endpoint is not part of the
// published StatusIQ API reference; callers should handle 404/405 gracefully.
func (c *Client) DeleteStatusPage(ctx context.Context, id string) error {
	return c.Do(ctx, http.MethodDelete, "/statuspages/"+url.PathEscape(id), nil, nil, nil)
}

func (c *Client) ListStatusPages(ctx context.Context) ([]StatusPage, error) {
	var out []StatusPage
	if err := c.Do(ctx, http.MethodGet, "/statuspages", nil, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}
