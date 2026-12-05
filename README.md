# Wallet API

A Go wallet service for creating accounts, depositing funds, and transferring money between accounts. Amounts and balances use integer paise. SQLite stores account balances and the transaction ledger.

## Run locally

Start the server from the repository root with Go 1.23 or later.

```sh
go run ./cmd/server
```

The server listens on port `8080` and stores data in `./wallet.db`. Set `PORT` or `DB_PATH` to override either default. Check readiness with `curl http://localhost:8080/healthz`. Press Ctrl+C to shut down.

## Try the wallet with curl

Run these commands in a second terminal. They assume a fresh database where the first two account IDs are `1` and `2`. For an existing database, use the IDs returned by the create requests and fresh idempotency keys. The `-i` flag shows the HTTP status and replay header. In PowerShell 7.3 or later on Windows, use `curl.exe`.

```sh
# Check readiness, then create the sender and recipient. Each account starts at zero.
curl -i http://localhost:8080/healthz
curl -i -X POST http://localhost:8080/accounts
curl -i -X POST http://localhost:8080/accounts

# Deposit 10,000 paise. Expect 200 and balance 10000.
curl -i -H 'Content-Type: application/json' -H 'Idempotency-Key: curl-deposit' -d '{"amount":10000}' http://localhost:8080/accounts/1/deposits

# Transfer 2,500 paise. Expect 201 and a transfer record.
curl -i -H 'Content-Type: application/json' -H 'Idempotency-Key: curl-transfer' -d '{"from":1,"to":2,"amount":2500}' http://localhost:8080/transfers

# Retry the same transfer. Expect the original 201 response and Idempotent-Replayed: true.
curl -i -H 'Content-Type: application/json' -H 'Idempotency-Key: curl-transfer' -d '{"amount":2500,"to":2,"from":1}' http://localhost:8080/transfers

# Attempt an overdraft. Expect 422 and the error code insufficient_funds.
curl -i -H 'Content-Type: application/json' -d '{"from":1,"to":2,"amount":999999}' http://localhost:8080/transfers

# Read the final balances. Expect 7500 for the sender and 2500 for the recipient.
curl -i http://localhost:8080/accounts/1
curl -i http://localhost:8080/accounts/2
```
