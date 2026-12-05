package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/sethiaeeshaan/idempotent-wallet-service/internal/store"
)

type attempt struct {
	from, to, amount int64
}

func (s walletServer) sendTransfer(a attempt) (status int, err error) {
	body := fmt.Sprintf(`{"from":%d,"to":%d,"amount":%d}`, a.from, a.to, a.amount)
	resp, err := s.Client().Post(s.URL+"/transfers", "application/json", strings.NewReader(body))
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, resp.Body.Close()) }()
	decoder := json.NewDecoder(resp.Body)
	switch resp.StatusCode {
	case http.StatusCreated:
		var row store.Transfer
		if err := decoder.Decode(&row); err != nil {
			return 0, err
		}
		if row.ID <= 0 || row.From != a.from || row.To != a.to || row.Amount != a.amount {
			return 0, fmt.Errorf("unexpected transfer record %+v", row)
		}
	case http.StatusUnprocessableEntity:
		var problem struct{ Error struct{ Code string } }
		if err := decoder.Decode(&problem); err != nil {
			return 0, err
		}
		if problem.Error.Code != "insufficient_funds" {
			return 0, fmt.Errorf("unexpected refusal %q", problem.Error.Code)
		}
	default:
		return 0, fmt.Errorf("unexpected HTTP status %d", resp.StatusCode)
	}
	return resp.StatusCode, nil
}

func (s walletServer) runTransfers(t *testing.T, attempts []attempt, workers int) (successes, refusals int) {
	t.Helper()
	type result struct {
		status int
		err    error
	}
	results := make([]result, len(attempts))
	start := make(chan struct{})
	var ready, done sync.WaitGroup
	ready.Add(workers)
	done.Add(workers)
	for worker := range workers {
		go func() {
			defer done.Done()
			ready.Done()
			<-start
			for i := worker; i < len(attempts); i += workers {
				results[i].status, results[i].err = s.sendTransfer(attempts[i])
			}
		}()
	}
	ready.Wait()
	close(start)
	done.Wait()
	for i, result := range results {
		if result.err != nil {
			t.Fatalf("attempt %d %+v: %v", i, attempts[i], result.err)
		}
		switch result.status {
		case http.StatusCreated:
			successes++
		case http.StatusUnprocessableEntity:
			refusals++
		}
	}
	return successes, refusals
}

func TestDoubleSpend(t *testing.T) {
	s := newTestServer(t)
	from, to := s.create(t), s.create(t)
	s.deposit(t, from, 100)
	attempts := make([]attempt, 50)
	for i := range attempts {
		attempts[i] = attempt{from, to, 100}
	}
	successes, refusals := s.runTransfers(t, attempts, 50)
	if successes != 1 || refusals != 49 {
		t.Errorf("successes = %d, refusals = %d; want 1 and 49", successes, refusals)
	}
	s.checkBalance(t, from, 0)
	s.checkBalance(t, to, 100)
	s.checkTransferCount(t, 1)
}

func TestConcurrentTransfers_ConserveMoney(t *testing.T) {
	s := newTestServer(t)
	ids := make([]int64, 5)
	for i := range ids {
		ids[i] = s.create(t)
		s.deposit(t, ids[i], 1000)
	}
	const seed1, seed2 = 42, 17
	t.Logf("PCG workload seeds: %d, %d", seed1, seed2)
	random := rand.New(rand.NewPCG(seed1, seed2))
	attempts := make([]attempt, 1000)
	for i := range attempts {
		from := random.IntN(len(ids))
		to := (from + 1 + random.IntN(len(ids)-1)) % len(ids)
		attempts[i] = attempt{ids[from], ids[to], 1 + random.Int64N(500)}
	}
	successes, refusals := s.runTransfers(t, attempts, 20)
	if successes+refusals != len(attempts) || refusals == 0 {
		t.Errorf("unexpected outcome counts: %d successes, %d refusals", successes, refusals)
	}
	s.checkTransferCount(t, successes)
	db := s.ledgerReader(t)
	var total int64
	for _, id := range ids {
		var expected int64
		err := db.QueryRow(`
			SELECT SUM(CASE WHEN to_account = ? THEN amount ELSE -amount END)
			FROM ledger WHERE to_account = ? OR from_account = ?`, id, id, id).Scan(&expected)
		if err != nil {
			t.Fatal(err)
		}
		var account store.Account
		s.request(t, "GET", fmt.Sprintf("/accounts/%d", id), "", 200, &account)
		if account.Balance != expected || account.Balance < 0 {
			t.Errorf("account %d balance = %d, ledger balance = %d", id, account.Balance, expected)
		}
		total += account.Balance
	}
	if total != 5000 {
		t.Errorf("total balance = %d paise, want 5000", total)
	}
}
