.PHONY: build up down ps logs api-logs worker-logs test test-integration eval benchmark migrate seed clean help

build:
	docker compose build

up:
	docker compose up -d

down:
	docker compose down

ps:
	docker compose ps

logs:
	docker compose logs -f

api-logs:
	docker compose logs -f api

worker-logs:
	docker compose logs -f worker

test:
	cd services/api && go test ./tests/... -v
	cd services/worker && go test ./tests/... -v
	cd services/ai-engine && pytest tests/ -v

test-integration:
	cd services/api && go test ./tests/... -tags=integration -v

eval:
	docker compose exec -T -e QDRANT_URL=http://qdrant:6333 ai-engine python -m evaluations.eval_hypotheses --dataset golden --with-rag

benchmark:
	python scripts/benchmark.py --strict

migrate:
	docker compose exec -T postgres psql -U incidentiq -d incidentiq -f /dev/stdin < services/api/migrations/001_create_services.up.sql

seed:
	./scripts/seed.sh

clean:
	docker compose down -v --remove-orphans

help:
	@echo "IncidentIQ targets: build, up, down, ps, logs, test, test-integration, seed, clean"
