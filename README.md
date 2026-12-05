# Wallet API

A Go wallet service for creating accounts, depositing funds, and transferring money between accounts. Amounts and balances use integer paise. SQLite stores account balances and the transaction ledger.

## Run with Docker

Start the service from the repository root.

```sh
docker compose up --build
```

Open a second terminal and run the curl walkthrough below. Compose publishes the service on `localhost:8080` and keeps the SQLite file in the `wallet-data` named volume. To check persistence, note the two final balances, run `docker compose down`, then `docker compose up -d`, and repeat the two balance requests. The balances should still be 7,500 and 2,500 paise. The `-v` option to `down` removes the volume and its data.

## Run with Go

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

## Test

Run `go test -race -count=1 ./...` with Go and a C toolchain, or `docker build --target test .` with Docker. Tests start the real HTTP router against temporary SQLite files. The double-spend test sends 50 requests against a balance that can fund one transfer. A second test runs 1,000 transfers across five accounts and reconciles each final balance against its ledger entries.

## API

| Method and path | Request | Success |
| --- | --- | --- |
| `POST /accounts` | Empty body or `{}` | `201` with the new account and zero balance |
| `GET /accounts/{id}` | | `200` with the account and its balance |
| `POST /accounts/{id}/deposits` | `{"amount":10000}` | `200` with the updated account |
| `POST /transfers` | `{"from":1,"to":2,"amount":2500}` | `201` with the transfer record |
| `GET /healthz` | | `200` with `{"status":"ok"}` after a database ping |

Amounts must be positive integers up to 1,000,000,000,000 paise per operation. Request bodies are limited to 64 KiB. Errors include a machine-readable code, for example `{"error":{"code":"insufficient_funds","message":"sender has insufficient funds"}}`.

| Status | Error codes |
| --- | --- |
| 400 | `invalid_request`, `invalid_amount`, `same_account`, `invalid_idempotency_key` |
| 404 | `account_not_found`, `not_found` |
| 405 | `method_not_allowed` |
| 422 | `insufficient_funds`, `idempotency_key_reused` |
| 500 | `internal` |

## Design notes

Each deposit or transfer updates balances and inserts a ledger entry in one SQLite transaction. A transfer debits the sender with `UPDATE … WHERE id = ? AND balance >= ?`. This permits an exact-balance transfer and refuses an overdraft. A database constraint also enforces nonnegative balances.

All three POST routes accept an optional `Idempotency-Key` of 1–255 characters. The service stores a successful response in the same transaction as the wallet operation. A retry with the same key, method, path, and decoded payload returns the original status and body with `Idempotent-Replayed: true`. A different request with that key receives `422`. Failed operations leave the key available for retry.

