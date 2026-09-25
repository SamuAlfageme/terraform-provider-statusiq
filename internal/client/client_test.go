package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestRefreshTokenFlowAndHeaders(t *testing.T) {
	var tokenCalls atomic.Int32
	accounts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/oauth/v2/token" {
			t.Fatalf("unexpected accounts path %s", r.URL.Path)
		}
		_ = r.ParseForm()
		if r.Form.Get("grant_type") != "refresh_token" || r.Form.Get("refresh_token") != "rt" ||
			r.Form.Get("client_id") != "cid" || r.Form.Get("client_secret") != "cs" {
			t.Fatalf("unexpected token form: %v", r.Form)
		}
		tokenCalls.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "at", "expires_in": 3600})
	}))
	defer accounts.Close()

	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Zoho-oauthtoken at" {
			t.Errorf("Authorization = %q", got)
		}
		if got := r.Header.Get("Accept"); got != "application/json; version=2.0" {
			t.Errorf("Accept = %q", got)
		}
		if ck, err := r.Cookie("zaaid"); err != nil || ck.Value != "bu1" {
			t.Errorf("zaaid cookie missing: %v", err)
		}
		_, _ = w.Write([]byte(`{"code":0,"message":"success","data":{"statuspage_id":123,"statuspage_display_name":"x"}}`))
	}))
	defer api.Close()

	c, err := New(Config{APIBaseURL: api.URL, AccountsBaseURL: accounts.URL, ClientID: "cid", ClientSecret: "cs", RefreshToken: "rt", ZAAID: "bu1"})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		sp, err := c.GetStatusPage(context.Background(), "123")
		if err != nil {
			t.Fatal(err)
		}
		if sp.ID != "123" {
			t.Fatalf("numeric id not decoded as string: %q", sp.ID)
		}
	}
	if n := tokenCalls.Load(); n != 1 {
		t.Fatalf("expected token to be cached, got %d token calls", n)
	}
}

func TestRetriesOnceAfter401(t *testing.T) {
	var tokenCalls atomic.Int32
	accounts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := tokenCalls.Add(1)
		tok := "stale"
		if n > 1 {
			tok = "fresh"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": tok, "expires_in": 3600})
	}))
	defer accounts.Close()

	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Zoho-oauthtoken fresh" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"code":401,"message":"Invalid OAuth token"}`))
			return
		}
		_, _ = w.Write([]byte(`{"code":0,"message":"success","data":[]}`))
	}))
	defer api.Close()

	c, _ := New(Config{APIBaseURL: api.URL, AccountsBaseURL: accounts.URL, ClientID: "cid", ClientSecret: "cs", RefreshToken: "rt"})
	if _, err := c.ListStatusPages(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := tokenCalls.Load(); n != 2 {
		t.Fatalf("expected 2 token calls, got %d", n)
	}
}

func TestAPIErrorAndNotFound(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"code":1002,"message":"Status page does not exist."}`))
	}))
	defer api.Close()

	c, _ := New(Config{APIBaseURL: api.URL, AccessToken: "static"})
	_, err := c.GetStatusPage(context.Background(), "1")
	if !IsNotFound(err) {
		t.Fatalf("expected not found, got %v", err)
	}
	if got := err.Error(); got != "statusiq API error (HTTP 404, code 1002): Status page does not exist." {
		t.Fatalf("unexpected error message %q", got)
	}
}

func TestNonZeroCodeIsError(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"code":2001,"message":"Invalid input"}`))
	}))
	defer api.Close()

	c, _ := New(Config{APIBaseURL: api.URL, AccessToken: "static"})
	if _, err := c.ListStatusPages(context.Background()); err == nil {
		t.Fatal("expected error for non-zero code")
	}
}

func TestNewValidatesCredentials(t *testing.T) {
	if _, err := New(Config{APIBaseURL: "https://x"}); err == nil {
		t.Fatal("expected error without credentials")
	}
	if _, err := New(Config{APIBaseURL: "https://x", ClientID: "a", ClientSecret: "b", RefreshToken: "c"}); err == nil {
		t.Fatal("expected error without accounts URL")
	}
}

func TestFlexInt(t *testing.T) {
	var v struct {
		A FlexInt `json:"a"`
		B FlexInt `json:"b"`
	}
	if err := json.Unmarshal([]byte(`{"a":"2","b":3}`), &v); err != nil {
		t.Fatal(err)
	}
	if v.A != 2 || v.B != 3 {
		t.Fatalf("got %+v", v)
	}
}
