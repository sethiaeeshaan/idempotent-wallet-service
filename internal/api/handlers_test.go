package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sethiaeeshaan/idempotent-wallet-service/internal/store"
)

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})
	server := httptest.NewServer(NewRouter(s))
	t.Cleanup(server.Close)
	return server
}

func TestWalletRoutes(t *testing.T) {
	server := newTestServer(t)
	for _, tc := range []struct {
		method, path, body string
		status             int
		field              string
		want               any
	}{
		{"GET", "/healthz", "", 200, "status", "ok"},
		{"POST", "/accounts", "", 201, "id", json.Number("1")},
		{"POST", "/accounts", "{}", 201, "id", json.Number("2")},
		{"POST", "/accounts/1/deposits", `{"amount":10000}`, 200, "balance", json.Number("10000")},
		{"POST", "/transfers", `{"from":1,"to":2,"amount":2500}`, 201, "amount", json.Number("2500")},
		{"GET", "/accounts/1", "", 200, "balance", json.Number("7500")},
		{"GET", "/accounts/2", "", 200, "balance", json.Number("2500")},
	} {
		req, err := http.NewRequest(tc.method, server.URL+tc.path, strings.NewReader(tc.body))
		if err != nil {
			t.Fatal(err)
		}
		resp, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var body map[string]any
		decoder := json.NewDecoder(resp.Body)
		decoder.UseNumber()
		err = decoder.Decode(&body)
		if closeErr := resp.Body.Close(); closeErr != nil {
			t.Errorf("close response body: %v", closeErr)
		}
		if err != nil || resp.StatusCode != tc.status || resp.Header.Get("Content-Type") != "application/json" || body[tc.field] != tc.want {
			t.Fatalf("%s %s: status %d, body %v, decode error %v", tc.method, tc.path, resp.StatusCode, body, err)
		}
	}
}
