package store

import (
	"context"
	"database/sql"
	"errors"
)

const MaxAmount int64 = 1_000_000_000_000

var ErrInvalidAmount = errors.New("amount outside allowed range")

type Account struct {
	ID        int64  `json:"id"`
	Balance   int64  `json:"balance"`
	CreatedAt string `json:"created_at"`
}

func readAccount(row *sql.Row) (Account, error) {
	var account Account
	err := row.Scan(&account.ID, &account.Balance, &account.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Account{}, ErrNotFound
	}
	return account, err
}

func (t *Tx) CreateAccount(ctx context.Context) (Account, error) {
	return readAccount(t.tx.QueryRowContext(ctx,
		"INSERT INTO accounts DEFAULT VALUES RETURNING id, balance, created_at"))
}

func (t *Tx) GetAccount(ctx context.Context, id int64) (Account, error) {
	return readAccount(t.tx.QueryRowContext(ctx,
		"SELECT id, balance, created_at FROM accounts WHERE id = ?", id))
}

func (t *Tx) Deposit(ctx context.Context, id, amount int64) (Account, error) {
	if amount <= 0 || amount > MaxAmount {
		return Account{}, ErrInvalidAmount
	}
	account, err := readAccount(t.tx.QueryRowContext(ctx,
		"UPDATE accounts SET balance = balance + ? WHERE id = ? RETURNING id, balance, created_at",
		amount, id))
	if err != nil {
		return Account{}, err
	}
	_, err = t.tx.ExecContext(ctx,
		"INSERT INTO ledger (kind, to_account, amount) VALUES ('deposit', ?, ?)", id, amount)
	if err != nil {
		return Account{}, err
	}
	return account, nil
}
