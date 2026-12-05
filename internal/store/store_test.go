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

func TestStoreTransfer(t *testing.T) {
	for _, tc := range []struct {
		name   string
		from   int64
		to     int64
		amount int64
		want   error
	}{
		{"partial balance", 1, 2, 2500, nil},
		{"exact balance", 1, 2, 10000, nil},
		{"insufficient funds", 1, 2, 10001, ErrInsufficientFunds},
		{"missing recipient before insufficient funds", 1, 3, 10001, ErrNotFound},
		{"missing sender", 3, 2, 1, ErrNotFound},
		{"same account", 1, 1, 1, ErrSameAccount},
		{"zero amount", 1, 2, 0, ErrInvalidAmount},
		{"above limit", 1, 2, MaxAmount + 1, ErrInvalidAmount},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, err := Open(filepath.Join(t.TempDir(), "wallet.db"))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { s.Close() })
			ctx := context.Background()
			_, err = s.db.ExecContext(ctx, "INSERT INTO accounts (id, balance) VALUES (1, 10000), (2, 0)")
			if err != nil {
				t.Fatal(err)
			}

			var transfer Transfer
			err = s.InTx(ctx, func(tx *Tx) error {
				var err error
				transfer, err = tx.Transfer(ctx, tc.from, tc.to, tc.amount)
				return err
			})
			if !errors.Is(err, tc.want) {
				t.Fatalf("transfer error = %v, want %v", err, tc.want)
			}
			var moved, wantRows int64
			if tc.want == nil {
				moved, wantRows = tc.amount, 1
				if transfer.ID <= 0 || transfer.From != tc.from || transfer.To != tc.to ||
					transfer.Amount != moved || transfer.CreatedAt == "" {
					t.Fatalf("unexpected transfer: %+v", transfer)
				}
			}
			for id, want := range map[int64]int64{1: 10000 - moved, 2: moved} {
				var balance int64
				if err := s.db.QueryRow("SELECT balance FROM accounts WHERE id = ?", id).Scan(&balance); err != nil {
					t.Fatal(err)
				}
				if balance != want {
					t.Errorf("account %d balance = %d, want %d", id, balance, want)
				}
			}
			var rows int64
			if err := s.db.QueryRow("SELECT count(*) FROM ledger WHERE kind = 'transfer'").Scan(&rows); err != nil {
				t.Fatal(err)
			}
			if rows != wantRows {
				t.Errorf("transfer rows = %d, want %d", rows, wantRows)
			}
		})
	}
}
