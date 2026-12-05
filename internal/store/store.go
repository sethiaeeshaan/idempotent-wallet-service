package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

var (
	ErrInvalidAmount     = errors.New("amount outside allowed range")
	ErrNotFound          = errors.New("account not found")
	ErrInsufficientFunds = errors.New("insufficient funds")
	ErrSameAccount       = errors.New("cannot transfer to same account")
	ErrKeyReused         = errors.New("idempotency key reused with different request")
)

func Open(path string) (*Store, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve database path: %w", err)
	}
	uri := url.URL{
		Scheme: "file",
		Path:   "/" + strings.TrimPrefix(filepath.ToSlash(absolute), "/"),
		RawQuery: "_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)" +
			"&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)&_txlock=immediate",
	}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db}
	ctx := context.Background()
	err = s.InTx(ctx, func(t *Tx) error {
		_, terr := t.tx.ExecContext(ctx, schema)
		return terr
	})
	if err != nil {
		return nil, errors.Join(fmt.Errorf("initialize wallet database: %w", err), db.Close())
	}
	return s, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

func (s *Store) InTx(ctx context.Context, fn func(*Tx) error) (terr error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if rollbackErr := tx.Rollback(); rollbackErr != nil && !errors.Is(rollbackErr, sql.ErrTxDone) {
			terr = errors.Join(terr, fmt.Errorf("rollback: %w", rollbackErr))
		}
	}()
	if terr = fn(&Tx{tx: tx}); terr != nil {
		return terr
	}
	return tx.Commit()
}
