# ============================================================
# IncidentIQ Makefile
# ============================================================

.PHONY: build up down logs test migrate seed clean ps \
        shell-api shell-db api-logs worker-logs test-integration

# ── Docker Compose ───────────────────────────────────────────

## build: Build all Docker images
build:
	docker compose build

## up: Start all services in detached mode
up:
	docker compose up -d

## down: Stop and remove all containers
down:
	docker compose down

## ps: Show running container status
ps:
	docker compose ps

## logs: Tail logs for all services (Ctrl-C to exit)
logs:
	docker compose logs -f

## api-logs: Tail logs for the API service only
api-logs:
	docker compose logs -f api

## worker-logs: Tail logs for the worker service only
worker-logs:
	docker compose logs -f worker

# ── Shells ───────────────────────────────────────────────────

## shell-api: Open a shell inside the running api container
shell-api:
	docker compose exec api sh

## shell-db: Open a psql shell inside the postgres container
shell-db:
	docker compose exec postgres psql -U incidentiq -d incidentiq

# ── Go API ───────────────────────────────────────────────────

## test: Run Go unit tests for all services
test:
	go test ./services/api/... -v -race -coverprofile=coverage.out
	go tool cover -html=coverage.out -o coverage.html
	@echo "Coverage report: coverage.html"

## test-integration: Run integration tests (requires running stack)
test-integration:
	go test ./services/api/tests/... -v -tags=integration

# ── Database ─────────────────────────────────────────────────

## migrate: Apply all pending goose migrations
migrate:
	goose -dir services/api/migrations postgres "$(DATABASE_URL)" up

## migrate-status: Show migration status
migrate-status:
	goose -dir services/api/migrations postgres "$(DATABASE_URL)" status

## migrate-down: Rollback the last migration
migrate-down:
	goose -dir services/api/migrations postgres "$(DATABASE_URL)" down

## seed: Seed the database with sample incident data
seed:
	go run scripts/seed/main.go

# ── Code Generation ──────────────────────────────────────────

## generate: Run sqlc code generation
generate:
	cd services/api && sqlc generate

# ── Cleanup ──────────────────────────────────────────────────

## clean: Remove build artifacts, coverage files, and generated binaries
clean:
	rm -f coverage.out coverage.html
	rm -rf bin/ dist/
	find . -name "*.exe" -delete
	docker compose down -v --remove-orphans

# ── Help ─────────────────────────────────────────────────────

## help: Show this help message
help:
	@echo ""
	@echo "IncidentIQ – Available Make Targets"
	@echo "====================================="
	@grep -E '^## ' Makefile | sed 's/## /  /'
	@echo ""

.DEFAULT_GOAL := help
