include .env
export

# Variables
GO ?= go
GOOSE ?= goose
MIGRATIONS_DIR ?= ../Migrations
DB_DSN ?= host=$(DB_HOST) port=$(DB_PORT) user=$(DB_USER) password=$(DB_PASSWORD) dbname=$(DB_NAME) sslmode=$(DB_SSLMODE)

.PHONY: run migrate-up migrate-down migrate-status test tidy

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

migrate-up:
	$(GOOSE) -dir $(MIGRATIONS_DIR) postgres "$(DB_DSN)" up

migrate-down:
	$(GOOSE) -dir $(MIGRATIONS_DIR) postgres "$(DB_DSN)" down

migrate-status:
	$(GOOSE) -dir $(MIGRATIONS_DIR) postgres "$(DB_DSN)" status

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

.PHONY: docker-up docker-down

test-api:
	newman run postman/PAY-LANGGAN.postman_collection.json -e postman/PAY-LANGGAN.local.postman_environment.json

.PHONY: docker-up docker-down test-api

docker-up:
	docker compose up -d

docker-down:
	docker compose down
