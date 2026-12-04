.PHONY: start stop build push pull up down ps logs test test-integration eval benchmark seed clean help

start:
	./scripts/start.sh --seed

stop:
	./scripts/stop.sh

build:
	PULL_POLICY=never docker compose build

push:
	docker compose build api worker ai-engine frontend
	docker compose push api worker ai-engine frontend

pull:
	docker compose pull api worker ai-engine frontend

up:
	docker compose pull api worker ai-engine frontend
	docker compose up -d

down:
	docker compose down

ps:
	docker compose ps

logs:
	docker compose logs -f

test:
	cd services/api && go test ./tests/... -v
	cd services/worker && go test ./tests/... -v
	docker compose exec -T ai-engine pytest tests/ -v

test-integration:
	cd services/api && go test ./tests/... -tags=integration -v

eval:
	docker compose exec -T -e QDRANT_URL=http://qdrant:6333 ai-engine python -m evaluations.eval_hypotheses --dataset golden --with-rag

benchmark:
	python3 scripts/benchmark.py --strict

seed:
	python3 scripts/seed.py

clean:
	./scripts/stop.sh --runtime all --clean

help:
	@echo "IncidentIQ targets: start, stop, build, up, down, ps, logs, test, eval, benchmark, seed, clean"
