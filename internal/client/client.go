// Package client implements a minimal HTTP client for the StatusIQ REST API.
//
// API reference: https://www.site24x7.com/help/statusiq/api/
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// DataCenter holds the API and Zoho Accounts endpoints for a StatusIQ data center.
type DataCenter struct {
	APIBaseURL      string
	AccountsBaseURL string
}

// DataCenters maps the short data center code to its endpoints.
var DataCenters = map[string]DataCenter{
	"us": {APIBaseURL: "https://www.site24x7.com/sp/api", AccountsBaseURL: "https://accounts.zoho.com"},
	"eu": {APIBaseURL: "https://www.site24x7.eu/sp/api", AccountsBaseURL: "https://accounts.zoho.eu"},
	"cn": {APIBaseURL: "https://www.site24x7.cn/sp/api", AccountsBaseURL: "https://accounts.zoho.com.cn"},
	"in": {APIBaseURL: "https://www.site24x7.in/sp/api", AccountsBaseURL: "https://accounts.zoho.in"},
	"au": {APIBaseURL: "https://www.site24x7.net.au/sp/api", AccountsBaseURL: "https://accounts.zoho.com.au"},
}

// Config configures a Client.
type Config struct {
	// APIBaseURL is the StatusIQ API root, e.g. https://www.site24x7.com/sp/api.
	APIBaseURL string
	// AccountsBaseURL is the Zoho Accounts root used to mint access tokens.
	AccountsBaseURL string

	// Either AccessToken, or ClientID + ClientSecret + RefreshToken must be set.
	AccessToken  string
	ClientID     string
	ClientSecret string
	RefreshToken string

	// ZAAID selects a Business Unit account (sent as the "zaaid" cookie).
	ZAAID string
	// MSPCustomerZAAID selects an MSP customer account (sent as the "mc_zaaid" cookie).
	MSPCustomerZAAID string

	HTTPClient *http.Client
	UserAgent  string
	// MaxRetries is the number of retries on 429/5xx responses.
	MaxRetries int
}

// Client talks to the StatusIQ API.
type Client struct {
	cfg  Config
	http *http.Client

	mu          sync.Mutex
	accessToken string
	expiresAt   time.Time
}

// APIError is returned when the API answers with a non-2xx status or a non-zero code.
type APIError struct {
	StatusCode int
	Code       int
	Message    string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("statusiq API error (HTTP %d, code %d): %s", e.StatusCode, e.Code, e.Message)
}

// IsNotFound reports whether err is an API "not found" error.
func IsNotFound(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound
}

// New builds a Client from cfg.
func New(cfg Config) (*Client, error) {
	if cfg.APIBaseURL == "" {
		return nil, errors.New("APIBaseURL is required")
	}
	if cfg.AccessToken == "" && (cfg.ClientID == "" || cfg.ClientSecret == "" || cfg.RefreshToken == "") {
		return nil, errors.New("either an access token or client_id, client_secret and refresh_token must be configured")
	}
	if cfg.AccessToken == "" && cfg.AccountsBaseURL == "" {
		return nil, errors.New("AccountsBaseURL is required when using refresh token authentication")
	}
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: 60 * time.Second}
	}
	if cfg.UserAgent == "" {
		cfg.UserAgent = "terraform-provider-statusiq"
	}
	cfg.APIBaseURL = strings.TrimRight(cfg.APIBaseURL, "/")
	cfg.AccountsBaseURL = strings.TrimRight(cfg.AccountsBaseURL, "/")

	c := &Client{cfg: cfg, http: cfg.HTTPClient}
	if cfg.AccessToken != "" {
		c.accessToken = cfg.AccessToken
		// Static tokens are never refreshed.
		c.expiresAt = time.Time{}
	}
	return c, nil
}

// PublicURL turns a relative permalink returned by the API (e.g. "/sp/pv/xyz")
// into an absolute URL on the same host as the API.
func (c *Client) PublicURL(permalink string) string {
	if permalink == "" || strings.HasPrefix(permalink, "http://") || strings.HasPrefix(permalink, "https://") {
		return permalink
	}
	u, err := url.Parse(c.cfg.APIBaseURL)
	if err != nil {
		return permalink
	}
	return u.Scheme + "://" + u.Host + "/" + strings.TrimLeft(permalink, "/")
}

type tokenResponse struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int64  `json:"expires_in"`
	Error       string `json:"error"`
}

func (c *Client) canRefresh() bool {
	return c.cfg.RefreshToken != ""
}

// token returns a valid access token, refreshing it if needed.
func (c *Client) token(ctx context.Context, force bool) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.canRefresh() {
		return c.accessToken, nil
	}
	if !force && c.accessToken != "" && time.Now().Before(c.expiresAt) {
		return c.accessToken, nil
	}

	form := url.Values{}
	form.Set("client_id", c.cfg.ClientID)
	form.Set("client_secret", c.cfg.ClientSecret)
	form.Set("refresh_token", c.cfg.RefreshToken)
	form.Set("grant_type", "refresh_token")

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.AccountsBaseURL+"/oauth/v2/token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", c.cfg.UserAgent)

	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("requesting access token: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)

	var tr tokenResponse
	if err := json.Unmarshal(body, &tr); err != nil {
		return "", fmt.Errorf("decoding access token response (HTTP %d): %w", resp.StatusCode, err)
	}
	if resp.StatusCode != http.StatusOK || tr.Error != "" || tr.AccessToken == "" {
		msg := tr.Error
		if msg == "" {
			msg = strings.TrimSpace(string(body))
		}
		return "", fmt.Errorf("refreshing access token failed (HTTP %d): %s", resp.StatusCode, msg)
	}

	expiresIn := tr.ExpiresIn
	if expiresIn <= 0 {
		expiresIn = 3600
	}
	c.accessToken = tr.AccessToken
	// Refresh a minute early to avoid using a token that expires mid-request.
	c.expiresAt = time.Now().Add(time.Duration(expiresIn)*time.Second - time.Minute)
	return c.accessToken, nil
}

type envelope struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

// Do performs an API request against path (relative to the API root) and decodes
// the "data" member of the response envelope into out, when out is non-nil.
func (c *Client) Do(ctx context.Context, method, path string, query url.Values, in, out any) error {
	var payload []byte
	if in != nil {
		var err error
		payload, err = json.Marshal(in)
		if err != nil {
			return fmt.Errorf("encoding request body: %w", err)
		}
	}

	u := c.cfg.APIBaseURL + "/" + strings.TrimLeft(path, "/")
	if len(query) > 0 {
		u += "?" + query.Encode()
	}

	refreshed := false
	for attempt := 0; ; attempt++ {
		tok, err := c.token(ctx, false)
		if err != nil {
			return err
		}

		var body io.Reader
		if payload != nil {
			body = bytes.NewReader(payload)
		}
		req, err := http.NewRequestWithContext(ctx, method, u, body)
		if err != nil {
			return err
		}
		req.Header.Set("Accept", "application/json; version=2.0")
		req.Header.Set("Authorization", "Zoho-oauthtoken "+tok)
		req.Header.Set("User-Agent", c.cfg.UserAgent)
		if payload != nil {
			req.Header.Set("Content-Type", "application/json;charset=UTF-8")
		}
		if c.cfg.ZAAID != "" {
			req.AddCookie(&http.Cookie{Name: "zaaid", Value: c.cfg.ZAAID})
		}
		if c.cfg.MSPCustomerZAAID != "" {
			req.AddCookie(&http.Cookie{Name: "mc_zaaid", Value: c.cfg.MSPCustomerZAAID})
		}

		resp, err := c.http.Do(req)
		if err != nil {
			return fmt.Errorf("%s %s: %w", method, path, err)
		}
		respBody, readErr := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if readErr != nil {
			return fmt.Errorf("%s %s: reading response: %w", method, path, readErr)
		}

		// An expired token yields 401: refresh once and retry.
		if resp.StatusCode == http.StatusUnauthorized && c.canRefresh() && !refreshed {
			refreshed = true
			if _, err := c.token(ctx, true); err != nil {
				return err
			}
			continue
		}

		if (resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500) && attempt < c.cfg.MaxRetries {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(backoff(attempt)):
			}
			continue
		}

		var env envelope
		if len(respBody) > 0 {
			if err := json.Unmarshal(respBody, &env); err != nil && resp.StatusCode < 300 {
				return fmt.Errorf("%s %s: decoding response: %w", method, path, err)
			}
		}
		if resp.StatusCode >= 300 || env.Code != 0 {
			msg := env.Message
			if msg == "" {
				msg = strings.TrimSpace(string(respBody))
			}
			if msg == "" {
				msg = http.StatusText(resp.StatusCode)
			}
			return &APIError{StatusCode: resp.StatusCode, Code: env.Code, Message: msg}
		}

		if out != nil && len(env.Data) > 0 && string(env.Data) != "null" {
			if err := json.Unmarshal(env.Data, out); err != nil {
				return fmt.Errorf("%s %s: decoding data: %w", method, path, err)
			}
		}
		return nil
	}
}

func backoff(attempt int) time.Duration {
	d := time.Duration(1<<attempt) * time.Second
	if d > 30*time.Second {
		d = 30 * time.Second
	}
	return d
}
