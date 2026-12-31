# AGENT.md

Engineering standards and repository conventions for contributors and AI agents working on `search`.

## Core Principles

All new features and refactors must follow four rules (tracked in umbrella issue #11):

1. **Modularity**
   - Put each capability in its own focused package under `internal/` (existing: `internal/features`, `internal/webui`, `internal/scanner`, `internal/search`; planned: `internal/extractor`, `internal/scheduler`, `internal/mcp`).
   - Keep `cmd/` and `internal/api/` as thin adapters (flag parsing, HTTP mapping, formatting). Put business logic in `internal/`.
   - Do not duplicate handlers or domain logic across entry points.

2. **Interface-Based Design**
   - Define narrow interfaces at package boundaries (for example `webui.AssetProvider` in Go, or `SearchApiClient` in TypeScript under `web/src/api/client.ts`).
   - Inject dependencies through constructors so implementations can be mocked in tests or swapped without editing callers.

3. **Decoupling**
   - Separate scanning, content extraction, hashing, storage, search ranking, presentation (CLI / TUI / Web / Tray), and transports (HTTP / Unix socket / MCP / D-Bus).
   - Keep optional heavy dependencies behind Go build tags (e.g., `//go:build react_ui`) so default headless CLI builds remain small and dependency-light.
   - Use explicit request/response types and sentinel errors (e.g., `search.ErrInvalidQuery`) across boundaries.

4. **Feature Flags**
   - Gate new or experimental capabilities behind `internal/features.Registry`.
   - Resolution precedence: `default < config map (when config file lands in #20) < env (SEARCH_FEATURE_<NAME> / SEARCH_FEATURES) < CLI (--features)`.
   - `Flag.EnvVar` defaults to `SEARCH_FEATURE_<UPPER_NAME>` if omitted.
   - Keep defaults conservative so existing CLI and API behavior stays unchanged when flags are off.
   - Active flags and their sources are surfaced in `search status`.

## Formatting & Style

- Follow `.editorconfig`:
  - Go files: tabs (`gofmt` / `make fmt`).
  - Legacy vanilla web files (`cmd/web/`): 4 spaces.
  - React / Vite web client (`web/`): 2 spaces.
  - JSON / YAML: 2 spaces.
- Keep `gofmt -l cmd internal main.go` empty before committing.

## Build & Verification

Run the relevant checks before opening or updating a PR:

```bash
# Go tests, vet, formatting check
gofmt -l cmd internal main.go
make test
make vet

# Default build (vanilla UI)
make build

# Optional React + Vite + @wtasnorg/ui build and tests
(cd web && npm test)
make build-react
```

> FTS5 is mandatory for SQLite builds: always use `make` targets (or `CGO_ENABLED=1 CGO_CFLAGS="-DSQLITE_ENABLE_FTS5" CGO_LDFLAGS="-lm"`).

## Testing Expectations

- Add unit tests alongside new packages and bug fixes (`*_test.go`, `web/src/**/*.test.ts`).
- Prefer narrow interfaces and temp directories (`t.TempDir()`) over global state.
- For search/query changes, include end-to-end SQLite FTS5 tests verifying query behavior and error handling.

## Git & Documentation

- Work on a dedicated feature branch off `main`.
- Keep changes minimal and scoped to the target issue.
- Update `README.md`, `Usage.md`, `Development.md`, or `Architecture.md` when user-facing flags, behavior, or module layout change.
- See also: [Architecture.md](Architecture.md) and [Development.md](Development.md).
