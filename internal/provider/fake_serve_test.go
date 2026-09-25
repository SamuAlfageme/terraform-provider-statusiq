package provider

import (
	"net"
	"net/http"
	"os"
	"os/signal"
	"testing"
)

// TestServeFakeAPI serves the in-memory fake StatusIQ API until interrupted, so
// that real `tofu` runs can be tried without a StatusIQ account:
//
//	STATUSIQ_FAKE_ADDR=127.0.0.1:8099 go test ./internal/provider -run TestServeFakeAPI -v -timeout 0
//
//	export STATUSIQ_API_BASE_URL=http://127.0.0.1:8099/sp/api STATUSIQ_ACCOUNTS_BASE_URL=http://127.0.0.1:8099
//	export STATUSIQ_CLIENT_ID=x STATUSIQ_CLIENT_SECRET=x STATUSIQ_REFRESH_TOKEN=x
func TestServeFakeAPI(t *testing.T) {
	addr := os.Getenv("STATUSIQ_FAKE_ADDR")
	if addr == "" {
		t.Skip("set STATUSIQ_FAKE_ADDR to serve the fake StatusIQ API")
	}
	f, _ := newFakeStatusIQ(t)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: f}
	go func() { _ = srv.Serve(ln) }()
	t.Logf("fake StatusIQ API listening on http://%s/sp/api", addr)

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)
	<-stop
	_ = srv.Close()
}
