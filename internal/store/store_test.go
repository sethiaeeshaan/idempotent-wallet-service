package store

import (
	"context"
	"path/filepath"
	"testing"
)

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
