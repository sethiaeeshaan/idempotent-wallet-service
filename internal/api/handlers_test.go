package api

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sethiaeeshaan/idempotent-wallet-service/internal/store"
)

type walletServer struct {
	*httptest.Server
	dbPath string
}

func newTestServer(t *testing.T) walletServer {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.db")
	s, err := store.Open(path)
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
	return walletServer{server, path}
}

func (s walletServer) request(t *testing.T, method, path, body string, status int, result any) {
	t.Helper()
	req, err := http.NewRequest(method, s.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			t.Errorf("close response: %v", err)
		}
	}()
	if resp.StatusCode != status || resp.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("%s %s: got %s (%s), want %d JSON", method, path, resp.Status, resp.Header.Get("Content-Type"), status)
	}
	if err := json.NewDecoder(resp.Body).Decode(result); err != nil {
		t.Fatal(err)
	}
}

func (s walletServer) create(t *testing.T) int64 {
	t.Helper()
	var a store.Account
	s.request(t, "POST", "/accounts", "", 201, &a)
	if a.ID <= 0 || a.Balance != 0 {
		t.Fatalf("unexpected new account: %+v", a)
	}
	return a.ID
}

func (s walletServer) deposit(t *testing.T, id, amount int64) store.Account {
	t.Helper()
	var a store.Account
	s.request(t, "POST", fmt.Sprintf("/accounts/%d/deposits", id), fmt.Sprintf(`{"amount":%d}`, amount), 200, &a)
	return a
}

func (s walletServer) checkBalance(t *testing.T, id, want int64) {
	t.Helper()
	var a store.Account
	s.request(t, "GET", fmt.Sprintf("/accounts/%d", id), "", 200, &a)
	if a.ID != id || a.Balance != want {
		t.Errorf("read account %d: got %+v, want balance %d", id, a, want)
	}
}

func (s walletServer) ledgerReader(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", s.dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close ledger reader: %v", err)
		}
	})
	return db
}

func (s walletServer) checkTransferCount(t *testing.T, want int) {
	t.Helper()
	db := s.ledgerReader(t)
	var count int
	if err := db.QueryRow("SELECT count(*) FROM ledger WHERE kind = 'transfer'").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != want {
		t.Errorf("transfer rows = %d, want %d", count, want)
	}
}

func (s walletServer) checkError(t *testing.T, method, path, body string, status int, code string) {
	t.Helper()
	var problem struct {
		Error struct{ Code, Message string }
	}
	s.request(t, method, path, body, status, &problem)
	if problem.Error.Code != code || problem.Error.Message == "" {
		t.Errorf("got error %+v, want code %q and a message", problem.Error, code)
	}
}

func TestHealth(t *testing.T) {
	s := newTestServer(t)
	var result struct{ Status string }
	s.request(t, "GET", "/healthz", "", 200, &result)
	if result.Status != "ok" {
		t.Fatalf("health status = %q", result.Status)
	}
}

func TestDeposit_And_GetBalance(t *testing.T) {
	s := newTestServer(t)
	id := s.create(t)
	s.deposit(t, id, 700)
	a := s.deposit(t, id, 300)
	if a.ID != id || a.Balance != 1000 {
		t.Fatalf("second deposit returned %+v", a)
	}
	s.checkBalance(t, id, 1000)
}

func testSuccessfulTransfer(t *testing.T, amount int64) {
	t.Helper()
	s := newTestServer(t)
	from, to := s.create(t), s.create(t)
	s.deposit(t, from, 10000)
	body := fmt.Sprintf(`{"from":%d,"to":%d,"amount":%d}`, from, to, amount)
	var transfer store.Transfer
	s.request(t, "POST", "/transfers", body, 201, &transfer)
	if transfer.ID <= 0 || transfer.From != from || transfer.To != to || transfer.Amount != amount || transfer.CreatedAt == "" {
		t.Errorf("unexpected transfer: %+v", transfer)
	}
	s.checkBalance(t, from, 10000-amount)
	s.checkBalance(t, to, amount)
	s.checkTransferCount(t, 1)
}

func TestTransfer_Succeeds(t *testing.T) {
	testSuccessfulTransfer(t, 2500)
}

func TestTransfer_ExactBalanceAllowed(t *testing.T) {
	testSuccessfulTransfer(t, 10000)
}

func TestTransfer_RefusedWhenInsufficientFunds(t *testing.T) {
	s := newTestServer(t)
	from, to := s.create(t), s.create(t)
	s.deposit(t, from, 1000)
	body := fmt.Sprintf(`{"from":%d,"to":%d,"amount":1001}`, from, to)
	s.checkError(t, "POST", "/transfers", body, 422, "insufficient_funds")
	s.checkBalance(t, from, 1000)
	s.checkBalance(t, to, 0)
	s.checkTransferCount(t, 0)
}

func TestValidation(t *testing.T) {
	s := newTestServer(t)
	id := s.create(t)
	path := fmt.Sprintf("/accounts/%d/deposits", id)
	for _, tc := range []struct {
		name, path, body string
		status           int
		code             string
	}{
		{"zero", path, `{"amount":0}`, 400, "invalid_amount"},
		{"negative", path, `{"amount":-5}`, 400, "invalid_amount"},
		{"fraction", path, `{"amount":10.5}`, 400, "invalid_amount"},
		{"missing amount", path, "{}", 400, "invalid_amount"},
		{"string amount", path, `{"amount":"abc"}`, 400, "invalid_amount"},
		{"above limit", path, `{"amount":1000000000001}`, 400, "invalid_amount"},
		{"unknown field", path, `{"amount":1,"extra":2}`, 400, "invalid_request"},
		{"malformed", path, `{"amount":`, 400, "invalid_request"},
		{"trailing object", path, `{"amount":1} {}`, 400, "invalid_request"},
		{"oversized", path, `{"amount":1}` + strings.Repeat(" ", 64<<10), 400, "invalid_request"},
		{"nonnumeric id", "/accounts/nope/deposits", `{"amount":1}`, 400, "invalid_request"},
		{"missing account", "/accounts/999/deposits", `{"amount":1}`, 404, "account_not_found"},
		{"missing from", "/transfers", `{"to":1,"amount":1}`, 400, "invalid_request"},
		{"missing to", "/transfers", `{"from":1,"amount":1}`, 400, "invalid_request"},
		{"same account", "/transfers", `{"from":1,"to":1,"amount":1}`, 400, "same_account"},
		{"unknown sender", "/transfers", `{"from":999,"to":1,"amount":1}`, 404, "account_not_found"},
		{"unknown recipient before overdraft", "/transfers", `{"from":1,"to":999,"amount":1}`, 404, "account_not_found"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s.checkError(t, "POST", tc.path, tc.body, tc.status, tc.code)
		})
	}
	s.checkBalance(t, id, 0)
	s.checkTransferCount(t, 0)
}
