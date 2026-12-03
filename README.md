# Kumparan Article API

A Go article service with a newest-first feed, full-text search, and keyset pagination. PostgreSQL is the source of truth, OpenSearch serves full-text queries, and Redis caches search results. Writes are synced to OpenSearch through a transactional outbox worker.

## Features

- Create, read, update, and list articles.
- Newest-first feed with opaque cursor pagination.
- Full-text search over title and body (English and Indonesian analyzers).
- Filtering by author name or author ID.
- Redis cache with singleflight request coalescing for search results.
- Transactional outbox plus a background worker that indexes writes into OpenSearch.
- Bulk seeder for generating sample authors and articles.
- Swagger UI generated from handler annotations.
- Graceful HTTP shutdown.

## Tech Stack

| Component | Technology |
| --- | --- |
| Language | Go 1.26 |
| HTTP framework | Gin |
| Database | PostgreSQL 16, `pgx` v5 |
| Search | OpenSearch 2.19 |
| Cache | Redis 7 |
| API docs | Swaggo (`swag`, `gin-swagger`) |
| Local infrastructure | Docker Compose |

## Project Structure

```
cmd/
  api/            HTTP server entrypoint
  seeder/         Bulk data seeder CLI
internal/
  cache/          Redis cache with singleflight
  config/         Environment-based configuration
  cursor/         Opaque cursor encoding/decoding
  dto/            Request payloads
  handler/        Gin routes and Swagger annotations
  model/          Article and list response models
  postgres/       PostgreSQL store, list queries, outbox
  search/         OpenSearch client, index setup, bulk indexing
  seed/           Seeder implementation
  service/        Article business logic
  test/           Shared test helpers
  worker/         Outbox worker syncing Postgres to OpenSearch
migrations/       SQL schema
scripts/          OpenSearch index mapping
docs/             Generated Swagger documentation
```

## Prerequisites

- Go 1.26 or newer
- Docker and Docker Compose
- `make`
- `psql` (used by `make migrate` and `make reset-db`)
- `curl` (used by `make up` and `make index`)
- Swaggo CLI, only for regenerating API docs:

```bash
go install github.com/swaggo/swag/cmd/swag@v1.16.6
```

## Installation

```bash
git clone https://github.com/gadzz/kumparan-tugas2.git
cd kumparan-tugas2
make up
make migrate
```

Optionally load sample data:

```bash
make seed
```

Then start the API:

```bash
make run-api
```

The API listens on `http://localhost:8080` by default.

### Quick check

```bash
curl http://localhost:8080/healthz

curl -X POST http://localhost:8080/articles \
  -H 'Content-Type: application/json' \
  -d '{"author_id":"author-1","author_name":"Example Author","title":"Hello","body":"First article"}'

curl 'http://localhost:8080/articles?limit=10'
```

## Configuration

Configuration is read from environment variables. The application does not load a `.env` file automatically; export variables in your shell or pass them inline.

| Variable | Default | Description |
| --- | --- | --- |
| `HTTP_ADDR` | `:8080` | HTTP listen address |
| `DATABASE_URL` | local dev DSN in `internal/config` | PostgreSQL connection string |
| `OPENSEARCH_URL` | `http://localhost:9200` | OpenSearch base URL |
| `OPENSEARCH_INDEX` | `articles` | OpenSearch index name |
| `REDIS_ADDR` | `localhost:6379` | Redis address |
| `CACHE_TTL` | `10s` | Search cache TTL (Go duration) |
| `PG_MAX_CONNS` | `20` | Max PostgreSQL pool connections |

Example:

```bash
export HTTP_ADDR=:8080
export DATABASE_URL='postgres://<user>:<password>@localhost:5432/kumparan?sslmode=disable'
export OPENSEARCH_URL=http://localhost:9200
export OPENSEARCH_INDEX=articles
export REDIS_ADDR=localhost:6379
export CACHE_TTL=10s
export PG_MAX_CONNS=20
```

The defaults match the local services defined in `docker-compose.yml`. Do not commit real credentials.

## Running

### Start infrastructure

```bash
make up
```

Starts PostgreSQL, OpenSearch, and Redis, then waits until Postgres and OpenSearch are reachable.

### Apply migrations

```bash
make migrate
```

Runs `migrations/001_init.sql` against `DATABASE_URL`. The schema includes `authors`, `articles`, and `article_outbox`.

### Create the OpenSearch index

```bash
make index
```

Creates the index using `scripts/opensearch_index.json`. The seeder and API also ensure the index exists.

### Seed sample data

```bash
make seed
```

Generates authors and 1,000,000 articles, writes them to PostgreSQL, and bulk-indexes them into OpenSearch. This can take a while. To seed a smaller dataset, call the seeder directly:

```bash
go run ./cmd/seeder \
  -dsn 'postgres://<user>:<password>@localhost:5432/kumparan?sslmode=disable' \
  -os http://localhost:9200 \
  -index articles \
  -articles 10000
```

### Run the API

```bash
make run-api
```

### Reset the database

```bash
make reset-db
make migrate
```

Drops and recreates the public schema. This is destructive.

### Stop infrastructure

```bash
make down
```

## Makefile Commands

| Command | Description |
| --- | --- |
| `make up` | Start Docker Compose services and wait for readiness |
| `make down` | Stop Docker Compose services |
| `make migrate` | Apply the SQL migration |
| `make index` | Create the OpenSearch index |
| `make seed` | Bulk seed 1,000,000 articles |
| `make reset-db` | Drop and recreate the public schema |
| `make run-api` | Run the API server |
| `make swagger` | Regenerate Swagger docs |
| `make test` | Run `go test ./...` |

## API Documentation

Swagger UI:

```
http://localhost:8080/swagger/index.html
```

OpenAPI JSON:

```
http://localhost:8080/swagger/doc.json
```

Regenerate the documentation after changing annotations:

```bash
make swagger
```

This runs:

```bash
"$(go env GOPATH)/bin/swag" init -g cmd/api/main.go -o docs --parseDependency --parseInternal
```

## API Endpoints

| Method | Path | Description |
| --- | --- | --- |
| `POST` | `/articles` | Create an article |
| `GET` | `/articles` | List or search articles |
| `GET` | `/articles/{id}` | Get one article |
| `PUT` | `/articles/{id}` | Update title and body |
| `GET` | `/healthz` | Health check |

List query parameters: `limit`, `query`, `author`, `author_id`, `cursor`.

## Testing

Run all tests:

```bash
make test
```

or:

```bash
go test ./...
```

Run selected packages:

```bash
go test ./internal/postgres/
go test ./internal/seed/
```

Some packages contain integration tests that need running infrastructure. Start the services first:

```bash
make up
go test ./...
```

PostgreSQL-backed tests skip when the database is unreachable. OpenSearch integration tests use `OPENSEARCH_URL` and expect OpenSearch to be running. Custom endpoints can be supplied with:

- `TEST_DATABASE_URL` — PostgreSQL DSN for database tests
- `OPENSEARCH_URL` — OpenSearch base URL for search tests
