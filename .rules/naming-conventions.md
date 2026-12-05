# Naming Conventions

| Layer | Pattern | Examples |
|---|---|---|
| Go packages & dirs | Lowercase single word (`snake` avoided) | `handlers`, `repositories`, `incidents`, `graph` |
| Go files | `snake_case.go`, tests `*_test.go` | `incident_service.go`, `dependency_graph.go` |
| Go symbols | `PascalCase` exported, `camelCase` unexported | `NewGetTopologyHandler`, `pgIncidentRepo` |
| Python modules | `snake_case.py` | `context_optimizer.py`, `hypothesis_agent.py` |
| Python classes / funcs | `PascalCase` classes, `snake_case` functions | `HypothesisAgent`, `optimize_hypothesis_context` |
| React components | `PascalCase.jsx`, utilities `camelCase.js` | `EvaluationsView.jsx`, `client.js` |
| SQL migrations | `NNN_verb_entity.(up\|down).sql` | `009_create_baselines.up.sql` |
| Scripts & docs | `kebab-case` (or `start`/`stop`) | `generate-traces.py`, `architecture.md` |
| REST endpoints & JSON | Lowercase kebab paths, `snake_case` JSON keys | `/api/v1/blast-radius`, `affected_services` |
| Prometheus metrics | `incidentiq_<domain>_<metric>` | `incidentiq_eval_precision_at_1` |
| Container images | `bhargavasai9999/incidentiq:<service>-latest` | `bhargavasai9999/incidentiq:ai-engine-latest` |
