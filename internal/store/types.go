package store

import "database/sql"

type Store struct {
	db *sql.DB
}

type Tx struct {
	tx *sql.Tx
}

type KeyRecord struct {
	Hash   string
	Status int
	Body   []byte
}

type Account struct {
	ID        int64  `json:"id"`
	Balance   int64  `json:"balance"`
	CreatedAt string `json:"created_at"`
}

type Transfer struct {
	ID        int64  `json:"id"`
	From      int64  `json:"from"`
	To        int64  `json:"to"`
	Amount    int64  `json:"amount"`
	CreatedAt string `json:"created_at"`
}
