package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
)

type keyedResponse struct {
	status int
	body   string
	replay string
}

func (s walletServer) keyedPost(path, key, body string) (keyedResponse, error) {
	req, err := http.NewRequest("POST", s.URL+path, strings.NewReader(body))
	if err != nil {
		return keyedResponse{}, err
	}
	req.Header.Set("Idempotency-Key", key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.Client().Do(req)
	if err != nil {
		return keyedResponse{}, err
	}
	data, err := io.ReadAll(resp.Body)
	return keyedResponse{resp.StatusCode, string(data), resp.Header.Get("Idempotent-Replayed")}, errors.Join(err, resp.Body.Close())
}

func (s walletServer) postKey(t *testing.T, path, key, body string, status int) keyedResponse {
	t.Helper()
	got, err := s.keyedPost(path, key, body)
	if err != nil || got.status != status {
		t.Fatalf("POST %s: got %+v, err %v, want status %d", path, got, err, status)
	}
	return got
}

func checkReplay(t *testing.T, first, second keyedResponse) {
	t.Helper()
	if first.replay != "" || second.replay != "true" || first.body != second.body || first.status != second.status {
		t.Fatalf("original %+v, replay %+v", first, second)
	}
}

func (resp keyedResponse) checkCode(t *testing.T, code string) {
	t.Helper()
	var problem struct{ Error struct{ Code string } }
	if err := json.Unmarshal([]byte(resp.body), &problem); err != nil || problem.Error.Code != code {
		t.Fatalf("body %s, want %s, err %v", resp.body, code, err)
	}
}

func TestIdempotentAccountAndDeposit(t *testing.T) {
	s := newTestServer(t)
	first := s.postKey(t, "/accounts", "create", "", 201)
	checkReplay(t, first, s.postKey(t, "/accounts", "create", "{}", 201))
	if id := s.create(t); id != 2 {
		t.Fatalf("next account ID = %d, want 2", id)
	}
	const path = "/accounts/1/deposits"
	first = s.postKey(t, path, "deposit", `{"amount":100}`, 200)
	checkReplay(t, first, s.postKey(t, path, "deposit", `{ "amount": 100 }`, 200))
	s.postKey(t, path, "deposit", `{"amount":200}`, 422).checkCode(t, "idempotency_key_reused")
	s.postKey(t, "/accounts/2/deposits", "deposit", `{"amount":100}`, 422).checkCode(t, "idempotency_key_reused")
	s.postKey(t, "/transfers", "deposit", `{"from":1,"to":2,"amount":100}`, 422).checkCode(t, "idempotency_key_reused")
	s.checkBalance(t, 1, 100)
	s.checkBalance(t, 2, 0)
	var rows int
	if err := s.ledgerReader(t).QueryRow("SELECT count(*) FROM ledger").Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("ledger rows = %d, want 1, err %v", rows, err)
	}
}

func TestFailedRequestKeyNotStored(t *testing.T) {
	s := newTestServer(t)
	from, to := s.create(t), s.create(t)
	const body = `{"from":1,"to":2,"amount":100}`
	s.postKey(t, "/transfers", "transfer", body, 422).checkCode(t, "insufficient_funds")
	s.deposit(t, from, 100)
	first := s.postKey(t, "/transfers", "transfer", body, 201)
	checkReplay(t, first, s.postKey(t, "/transfers", "transfer", `{"amount":100,"to":2,"from":1}`, 201))
	s.checkBalance(t, from, 0)
	s.checkBalance(t, to, 100)
	s.checkTransferCount(t, 1)
}

func TestInvalidIdempotencyKey(t *testing.T) {
	s := newTestServer(t)
	for _, key := range []string{"", strings.Repeat("x", 256)} {
		s.postKey(t, "/accounts", key, "{}", 400).checkCode(t, "invalid_idempotency_key")
	}
	s.postKey(t, "/accounts", strings.Repeat("x", 255), "{}", 201)
}

func TestIdempotentConcurrent(t *testing.T) {
	s := newTestServer(t)
	from, to := s.create(t), s.create(t)
	s.deposit(t, from, 100)
	var responses [20]keyedResponse
	var errs [20]error
	start := make(chan struct{})
	var done sync.WaitGroup
	for i := range responses {
		done.Add(1)
		go func() {
			defer done.Done()
			<-start
			responses[i], errs[i] = s.keyedPost("/transfers", "shared", `{"from":1,"to":2,"amount":100}`)
		}()
	}
	close(start)
	done.Wait()
	originals := 0
	for i, resp := range responses {
		if errs[i] != nil || resp.status != 201 || resp.body != responses[0].body {
			t.Fatalf("request %d: %+v, err %v", i, resp, errs[i])
		}
		switch resp.replay {
		case "":
			originals++
		case "true":
		default:
			t.Fatalf("unexpected replay header %q", resp.replay)
		}
	}
	if originals != 1 {
		t.Fatalf("original responses = %d, want 1", originals)
	}
	s.checkBalance(t, from, 0)
	s.checkBalance(t, to, 100)
	s.checkTransferCount(t, 1)
}
