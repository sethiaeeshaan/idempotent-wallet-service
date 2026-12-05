package store

import (
	"context"
	"database/sql"
	"errors"
)

var ErrKeyExists = errors.New("idempotency key already stored")

func (t *Tx) LookupKey(ctx context.Context, key string) (*KeyRecord, error) {
	var rec KeyRecord
	err := t.tx.QueryRowContext(ctx,
		"SELECT request_hash, status, response FROM idempotency_keys WHERE key = ?", key).
		Scan(&rec.Hash, &rec.Status, &rec.Body)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &rec, nil
}

func (t *Tx) SaveKey(ctx context.Context, key string, rec KeyRecord) error {
	result, err := t.tx.ExecContext(ctx, `
		INSERT INTO idempotency_keys (key, request_hash, status, response) VALUES (?, ?, ?, ?)
		ON CONFLICT(key) DO NOTHING`, key, rec.Hash, rec.Status, rec.Body)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n == 0 {
		return ErrKeyExists
	}
	return err
}
