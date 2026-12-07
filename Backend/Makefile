include .env
export

# Variables
GO ?= go
MIGRATIONS_DIR ?= ../Migrations

.PHONY: run migrate-up migrate-status test tidy

run:
	$(GO) run ./cmd/api

.PHONY: worker
worker:
	$(GO) run ./cmd/worker

# Single-job shortcuts (same binary as `worker`, one job only).
.PHONY: payment-worker
payment-worker:
	$(GO) run ./cmd/worker -jobs=payments

.PHONY: platform-worker
platform-worker:
	$(GO) run ./cmd/worker -jobs=platform

.PHONY: email-worker
email-worker:
	$(GO) run ./cmd/worker -jobs=email

# goose cannot parse the YYYY-MM-DD-NN_name.sql file names; cmd/migrate
# applies them and records versions in goose_db_version. There is no down:
# restore a pg_dump backup instead.
migrate-up:
	$(GO) run ./cmd/migrate -dir $(MIGRATIONS_DIR) up

migrate-status:
	$(GO) run ./cmd/migrate -dir $(MIGRATIONS_DIR) status

test:
	$(GO) test ./... -v

tidy:
	$(GO) mod tidy
	$(GO) mod verify

# payments, platform-worker, billing and email-worker are deprecated wrappers
# around worker, kept for one release.
build:
	$(GO) build -o bin/api ./cmd/api
	$(GO) build -o bin/worker ./cmd/worker
	$(GO) build -o bin/payments ./cmd/payments
	$(GO) build -o bin/platform-worker ./cmd/platform-worker
	$(GO) build -o bin/billing ./cmd/billing
	$(GO) build -o bin/email-worker ./cmd/email-worker
	$(GO) build -o bin/create-super-admin ./cmd/create-super-admin
	$(GO) build -o bin/migrate ./cmd/migrate

.PHONY: docker-up docker-down

test-api:
	newman run postman/PAY-LANGGAN.postman_collection.json -e postman/PAY-LANGGAN.local.postman_environment.json

.PHONY: docker-up docker-down test-api

docker-up:
	docker compose up -d

docker-down:
	docker compose down
