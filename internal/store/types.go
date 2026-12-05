package store

import "database/sql"

type Store struct {
	db *sql.DB
}

type Tx struct {
	tx *sql.Tx
}

type Account struct {
	ID        int64  `json:"id"`
	Balance   int64  `json:"balance"`
	CreatedAt string `json:"created_at"`
}
