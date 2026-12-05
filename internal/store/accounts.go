package store

import (
	"context"
	"database/sql"
	"errors"
)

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

func (t *Tx) Transfer(ctx context.Context, from, to, amount int64) (Transfer, error) {
	if amount <= 0 || amount > MaxAmount {
		return Transfer{}, ErrInvalidAmount
	}
	if from == to {
		return Transfer{}, ErrSameAccount
	}
	var accounts int
	err := t.tx.QueryRowContext(ctx, "SELECT count(*) FROM accounts WHERE id IN (?, ?)", from, to).Scan(&accounts)
	if err != nil {
		return Transfer{}, err
	}
	if accounts != 2 {
		return Transfer{}, ErrNotFound
	}

	debit, err := t.tx.ExecContext(ctx,
		"UPDATE accounts SET balance = balance - ? WHERE id = ? AND balance >= ?", amount, from, amount)
	if err != nil {
		return Transfer{}, err
	}
	rows, err := debit.RowsAffected()
	if err != nil {
		return Transfer{}, err
	}
	if rows == 0 {
		return Transfer{}, ErrInsufficientFunds
	}
	_, err = t.tx.ExecContext(ctx, "UPDATE accounts SET balance = balance + ? WHERE id = ?", amount, to)
	if err != nil {
		return Transfer{}, err
	}

	var transfer Transfer
	err = t.tx.QueryRowContext(ctx, `
		INSERT INTO ledger (kind, from_account, to_account, amount) VALUES ('transfer', ?, ?, ?)
		RETURNING id, from_account, to_account, amount, created_at`, from, to, amount).
		Scan(&transfer.ID, &transfer.From, &transfer.To, &transfer.Amount, &transfer.CreatedAt)
	return transfer, err
}
