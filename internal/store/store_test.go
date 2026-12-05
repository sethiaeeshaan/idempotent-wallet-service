package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func TestAccountDeposit(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "wallet.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	ctx := context.Background()
	var updated Account
	err = s.InTx(ctx, func(tx *Tx) error {
		account, err := tx.CreateAccount(ctx)
		if err != nil {
			return err
		}
		if account.ID <= 0 || account.Balance != 0 || account.CreatedAt == "" {
			t.Fatalf("unexpected new account: %+v", account)
		}
		updated, err = tx.Deposit(ctx, account.ID, 2500)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	err = s.InTx(ctx, func(tx *Tx) error {
		got, err := tx.GetAccount(ctx, updated.ID)
		if err != nil {
			return err
		}
		if got != updated || got.Balance != 2500 {
			t.Fatalf("stored account = %+v, deposit returned %+v", got, updated)
		}
		if _, err := tx.Deposit(ctx, updated.ID, 0); !errors.Is(err, ErrInvalidAmount) {
			t.Fatalf("zero deposit error = %v, want ErrInvalidAmount", err)
		}
		_, err = tx.Deposit(ctx, updated.ID+1, 100)
		return err
	})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing account deposit error = %v, want ErrNotFound", err)
	}
	var count, total int64
	err = s.db.QueryRowContext(ctx,
		"SELECT count(*), sum(amount) FROM ledger WHERE kind = 'deposit' AND to_account = ?",
		updated.ID).Scan(&count, &total)
	if err != nil || count != 1 || total != updated.Balance {
		t.Fatalf("deposit ledger count = %d, total = %d, error = %v", count, total, err)
	}
}

func TestInTxRollsBackOnConstraintFailure(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "wallet test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	ctx := context.Background()
	if err := s.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	err = s.InTx(ctx, func(tx *Tx) error {
		if _, err := tx.tx.ExecContext(ctx, "INSERT INTO accounts DEFAULT VALUES"); err != nil {
			t.Fatal(err)
		}
		_, err := tx.tx.ExecContext(ctx,
			"INSERT INTO ledger (kind, to_account, amount) VALUES ('deposit', 999, 1)")
		return err
	})
	if err == nil {
		t.Fatal("expected foreign key constraint to reject missing account")
	}
	var count int
	if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM accounts").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("accounts after rollback = %d, want 0", count)
	}
}
