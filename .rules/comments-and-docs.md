# Comments, Docstrings, and Documentation Rules

## Code Comments
- **Explain Why, Not What**: Only keep inline comments when explaining non-obvious invariants, protocol constraints, or edge-case guards (e.g., cycle termination in BFS, fast-fail on v1beta-only fields). Delete obvious comments (`# Loop over items`, `// Return error`).
- **Crisp Public Docstrings**: Document exported Go types/functions (`// TypeName ...`) and Python classes/public functions in one concise sentence.
- **No Commented-Out Code**: Delete dead code paths or stale config files immediately rather than leaving them commented out.

## Documentation & Contract Sync
- Keep [README.md](../../README.md), [docs/architecture.md](../../docs/architecture.md), [docs/openapi.yaml](../../docs/openapi.yaml), and [docs/IncidentIQ.postman_collection.json](../../docs/IncidentIQ.postman_collection.json) synchronized whenever REST endpoints, CLI flags, env variables, or model defaults change.
- Only publish verified metrics and benchmark outputs observed directly from tool runs.
