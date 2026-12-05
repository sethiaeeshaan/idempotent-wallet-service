# Wallet API

A Go wallet service for creating accounts, depositing funds, and transferring money between accounts. Amounts and balances use integer paise. SQLite stores account balances and the transaction ledger.

## Run locally

Once the server is implemented, start it from the repository root with Go 1.23 or later.

```sh
go run ./cmd/server
```

The planned defaults are port `8080` and database file `./wallet.db`.
