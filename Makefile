SHELL := /bin/bash
COMPOSE := docker compose
SWAG ?= $(shell go env GOPATH)/bin/swag

DATABASE_URL ?= postgres://kumparan:kumparan@localhost:5432/kumparan?sslmode=disable
OPENSEARCH_URL ?= http://localhost:9200
INDEX ?= articles

.PHONY: up down migrate index seed run-api test swagger

up:
	$(COMPOSE) up -d
	@echo "waiting for postgres..."; \
	until $(COMPOSE) exec -T postgres pg_isready -U kumparan -d kumparan >/dev/null 2>&1; do sleep 1; done
	@echo "waiting for opensearch..."; \
	until curl -fsS $(OPENSEARCH_URL)/_cluster/health >/dev/null 2>&1; do sleep 2; done

down:
	$(COMPOSE) down

migrate:
	psql "$(DATABASE_URL)" -v ON_ERROR_STOP=1 -f migrations/001_init.sql

index:
	curl -fsS -X PUT "$(OPENSEARCH_URL)/$(INDEX)" \
		-H 'Content-Type: application/json' \
		--data-binary @scripts/opensearch_index.json

seed:
	go run ./cmd/seeder -dsn "$(DATABASE_URL)" -os "$(OPENSEARCH_URL)" -index "$(INDEX)" -articles 1000000

reset-db:
	psql "$(DATABASE_URL)" -v ON_ERROR_STOP=1 \
		-c "DROP SCHEMA public CASCADE; CREATE SCHEMA public;"

run-api:
	go run ./cmd/api

swagger:
	$(SWAG) init -g cmd/api/main.go -o docs --parseDependency --parseInternal

bench:
	go run ./cmd/bench -dsn "$(DATABASE_URL)" -os "$(OPENSEARCH_URL)" -index "$(INDEX)" -out docs/explain

test:
	go test ./...
