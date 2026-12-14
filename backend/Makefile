# ChargeSpot backend tasks. Requires: Go 1.25+, PostgreSQL 16 + PostGIS on this PC, golang-migrate CLI, sqlc CLI.
# On Windows without make, use scripts/setup-db.ps1 and `go run ./cmd/api` instead.
# On Windows, run via Git Bash or WSL (uses POSIX shell syntax).

ifneq (,$(wildcard ./.env))
include .env
export
endif

MIGRATIONS_DIR := db/migrations

.PHONY: help deps db-setup migrate-up migrate-down migrate-new seed sqlc run-api build test test-race lint

help:
	@echo "Targets: deps db-setup migrate-up migrate-down migrate-new name=x seed sqlc run-api build test test-race lint"

deps:
	go mod tidy

# One-time: role, database and extensions on the local server (asks for the postgres password).
db-setup:
	psql -U postgres -h localhost -v ON_ERROR_STOP=1 -f db/setup.sql

migrate-up:
	migrate -path $(MIGRATIONS_DIR) -database "$(DATABASE_URL)" up

migrate-down:
	migrate -path $(MIGRATIONS_DIR) -database "$(DATABASE_URL)" down 1

migrate-new:
	migrate create -ext sql -dir $(MIGRATIONS_DIR) -seq $(name)

seed:
	go run ./cmd/seed

sqlc:
	sqlc generate

run-api:
	go run ./cmd/api

# Integration tests use DATABASE_URL (loaded from .env) and are skipped without it.
test:
	go test ./... -count=1

# -race needs cgo (a C compiler); on Windows install one first.
test-race:
	go test ./... -race -count=1

build:
	go build -o bin/api ./cmd/api

lint:
	go vet ./...
