# Wallet API

A Go wallet service for creating accounts, depositing funds, and transferring money between accounts. Amounts and balances use integer paise. SQLite stores account balances and the transaction ledger.

## Run locally

Start the server from the repository root with Go 1.23 or later.

```sh
go run ./cmd/server
```

The server listens on port `8080` and stores data in `./wallet.db`. Set `PORT` or `DB_PATH` to override either default. Check readiness with `curl http://localhost:8080/healthz`. Press Ctrl+C to shut down.
