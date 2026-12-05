.PHONY: run test test-docker up down

run:
	go run ./cmd/server

test:
	go test -race -count=1 ./...

test-docker:
	docker build --target test .

up:
	docker compose up --build

down:
	docker compose down
