# Testing pattern

Write tests as business scenarios: name the behavior and expected outcome, keep setup small, and assert observable results rather than implementation details. Prefer readability over coverage percentage. Do not write tests only to raise coverage.

## Test layers

| What you are changing | Default test kind | How |
| --- | --- | --- |
| Gin handler, route, DTO binding, error envelope, API-visible outcome | **HTTP integration** | `httptest` through production `RegisterRoutes`, real module service, real SQLite |
| MCP tool registration, input schema, structured tool output, tool error text | **MCP integration** | Streamable HTTP + MCP client SDK through the module’s MCP handler (or shared server), real module service, real SQLite |
| Domain invariant or transition | **Domain unit** | Domain package only; no database, no mocks |
| Service branching, orchestration, error translation | **Service unit** | Real service + domain; **gomock** for repository ports and module APIs; fixed clocks / simple utilities may be real |
| SQL constraints, ordering, ranking, filter, pagination, reopen persistence | **Persistence** | Repository against SQLite with production migrations; skip trivial CRUD when HTTP/MCP already proves pass-through |
| Middleware, auth wiring, fetch hooks, worker composition, combined MCP tool registration | **Bootstrap** | Full `bootstrap.NewWithConfig` (or equivalent); backend critical journeys |
| Cross-module atomicity / rollback | **Selective cross-module** | Real orchestrator (e.g. `sourcelifecycle`) + real DB; add HTTP only when the outcome is API-visible |

HTTP+SQLite (module fixtures) is the **primary regression safety net** for API-visible behavior. MCP integration is the safety net for agent-facing tool contracts on the same services. Domain, Persistence, and Service unit prove what that layer uniquely owns. Bootstrap covers assembly that module HTTP/MCP fixtures intentionally omit.

## File naming and build tags

Use file names and build tags to make test intent obvious and to keep default local runs fast.

- Unit and default suite files use `*_test.go` and are included in `go test ./...`.
- Integration files use `*_it_test.go` and must include:
  - `//go:build integration`
  - `// +build integration`
- Run integration tests explicitly with `go test -tags=integration ./...`.
- Keep shared helpers untagged unless they are used only by integration files.

### HTTP integration

Handlers take the concrete `*service.Service`. Do not introduce a module-wide service interface so handlers can be unit-tested with mocks.

For module HTTP routes, use `internal/testkit/api.New(t)`; it mounts production handlers for **Entry**, **Source**, **Fetch**, and **SourceType** **without** auth middleware or fetch workers. Passing module HTTP tests does **not** prove auth or worker paths — use Bootstrap for those.

Cover contract, validation, status, error envelope, serialization, and representative outcomes. Do **not** replay every Persistence ranking/filter matrix at the HTTP layer: keep one or two API-visible cases and leave the matrix to Persistence.

### MCP integration

MCP tools are thin adapters over the same concrete module services as HTTP. Do not introduce a mockable service interface for MCP handlers.

Use Streamable HTTP with the MCP client SDK (`Connect` / `ListTools` / `CallTool`). Prefer `internal/testkit/mcp` for session connect, structured-output decode, and tool-error text. Do **not** use in-memory MCP transports as the default: production serves `/mcp` over Streamable HTTP.

Module MCP tests mount the module’s tools (Entry-only or Source-only) **without** auth middleware. Passing them does **not** prove JWT/API-key gates or the production combined tool set — use Bootstrap for those (auth on `/mcp`, and a smoke `ListTools` that the assembled server exposes all registered tool names).

Cover tool names, input schemas, structured outputs, `IsError` plus a useful message (not an HTTP-style error envelope), and representative outcomes. Do **not** replay the HTTP or Persistence business matrix at the MCP layer: business rules already proven via HTTP/Persistence need only a thin representative case when the tool path adds adapter-specific mapping.

### Service unit

Encourage a Service unit when the service has branching, multi-port orchestration, important error mapping, or order/side-effects that matter for correctness. Pure pass-through methods already covered by HTTP/Persistence do not require a Service unit.

- Mock **repository ports** and **module APIs** with **gomock** generated from the port/API interface.
- Deterministic simple utilities (for example a fixed clock) may be real implementations — do **not** require gomock for those.
- Use **real domain** types.
- Prefer `EXPECT()....Return` / `DoAndReturn` to stub behavior. Tighten matchers, call counts, or `gomock.InOrder` only when those details matter for correctness — not as a default `verify` of every collaborator.
- Generate mocks next to the interface owner, e.g. `modules/<m>/repository/mocks`, `modules/<m>/api/mocks`, via `//go:generate` on the port file.
- Do **not** use gomock for Persistence or HTTP integration tests.

Hand-rolled narrow stubs (embed the port, implement only methods under test) remain acceptable for tiny one-off seams until that package is migrated to gomock.

### Persistence

Use real SQLite and production Goose migrations. Do not mock SQL. Isolate each test with `testkit.NewDatabase(t)` (temp file DB). Prefer domain-language fixtures over raw SQL seed; raw SQL is reserved for cases that must assert DB/migration behavior directly.

Omit Persistence tests for **trivial CRUD** only when the adapter is pass-through and HTTP/MCP integration already proves representative persistence. Custom SQL, constraints, ordering, ranking, filters, and pagination still require Persistence ownership.

### Bootstrap

Treat Bootstrap tests as the backend stand-in for critical end-to-end journeys through the assembled app. They are not a substitute for frontend full-system E2E.

### Scenario ownership (avoid duplicate coverage)

| Scenario | Owns the proof |
| --- | --- |
| Domain invariant / state transition | Domain unit |
| SQL, ranking, filter, sort, pagination, constraint | Persistence |
| HTTP status, envelope, validation, serialization, client-visible outcome | HTTP integration |
| MCP tool schema, structured output, tool error text, adapter-visible outcome | MCP integration |
| Service orchestration / conflict / failure branches | Service unit (gomock) |
| Auth wiring, workers, full composition, combined MCP tool registration | Bootstrap |
| Cross-module atomicity | Orchestrator + real DB (+ HTTP if API-visible) |

A second layer may add a case only when it proves a **different** angle (e.g. Persistence proves SQL order; HTTP proves cursor envelope). Do not copy the same scenario matrix across layers.

## Fixtures

Integration tests (Persistence and HTTP) should read like business scenarios. Push DB/graph construction into fixtures.

- **Canonical fixtures** live under `internal/testkit/<module>/` (e.g. `testkit/source`, `testkit/entry`) and create data the owning module’s way (domain + sqlite adapter / service APIs as appropriate). Use them from MCP integration tests when seeding Sources/Entries for Arrange.
- **Consumer aliases** live with the consuming tests (or a thin consumer helper) and call the canonical fixture — e.g. Fetch may expose `ReadyToFetchRSS(...)` that delegates to `testkit/source`, never a second Source seeder.
- Name files that create reusable Arrange data as `fixture.go` under `internal/testkit/<module>/`, or `*_fixture_test.go` when they are package-local test-only fixtures.
- Do not label generic stubs/wiring as fixtures. Name those files by role (`*_harness_test.go`, `*_helpers_test.go`, `*_stub_test.go`) when they primarily provide mocks, in-memory stores, or orchestration wiring.
- Shared infrastructure stays in `internal/testkit` (`NewDatabase`, `Request`, `Decode`, `api.New`, `mcp.Connect`).
- Testkit helpers must **not** hide important business actions or assertions — keep those visible in the test body.
- Same-package adapter tests (`package sqlite`) must not import that module’s own `testkit/<module>` fixture if the fixture imports the same adapter — that is an import cycle. Compose the **other** module’s canonical fixture instead (e.g. entry sqlite tests use `testkit/source`) or use an external `package sqlite_test`.
- Fresh fixtures per test; no shared mutable fixture state across cases.
- Test names must describe expected behavior (`TestIngestionRecoversWhen...` / clear subtest names). Java-style `ShouldX_WhenY` is optional.

## One behavior per case

Each test or named subtest specifies one primary behavior and runs independently. A sorting case checks order; pagination, filtering, validation, state changes, and persistence belong in separate cases. Multiple assertions are fine when they describe the same outcome.

Use table-driven subtests for variations of one rule, with fresh mutable fixtures per case. Keep several steps together only when necessary to prove one behavior, such as reingestion preserving read/saved choices; put prerequisite actions in Arrange and persisted-state verification with the outcome. Prefer a small fixture helper or a little explicit setup duplication over combining unrelated checks to reuse setup.

## AAA sections

Use `// Arrange`, `// Act`, and `// Assert` comments to separate fixture/input setup, the operation under test, and its expected outcomes. Aim for one AAA sequence per case; repeated Act/Assert blocks are a signal to split independent behaviors. Add a short business description when useful, such as `// Act: ingest the same article again.`

Table-driven subtests may share immutable Arrange data outside the subtest; label local setup when present. Setup checks such as `require.NoError` belong with Arrange, and request helpers may validate transport status during Act. For a trivial getter asserted inline, `// Act & Assert` is sufficient. Label phases, not every statement; avoid consecutive Act comments for one business action.

## Shared database setup

Use `internal/testkit.NewDatabase(t)` for an isolated temporary SQLite file with production connection settings, all production migrations, and automatic cleanup. Use `testkit.Migrate(t, db)` when a persistence test needs to own and reopen its database. Do not copy schemas. Do not use in-memory SQLite as the default for Persistence/HTTP.

## HTTP assertions

Use `testkit.Request` and `testkit.Decode[T]` for transport boilerplate; keep business actions and assertions visible in each test. Check response fields and persisted state, not only status codes. For errors, check the business code and useful message; internal errors must not leak infrastructure details. Include the router's error middleware when checking the error envelope.

## MCP assertions

Use `testkit/mcp` for transport boilerplate (`Connect` / `ConnectURL`, `DecodeOutput`, `ErrorText`). Keep tool calls and business assertions visible in each test. For success, decode structured tool output and check persisted state when the outcome is stored. For errors, assert `IsError` and a useful message substring; do not invent an HTTP-style `{success, error:{code}}` envelope for MCP. Internal errors must not leak infrastructure details.

## Determinism

Use explicit timestamps and fixed historical state where practical instead of `time.Sleep`. Coordinate concurrent work explicitly. Keep background workers out of module fixtures: `NewWithConfig` starts fetch loops and the scheduler may enqueue on startup even with a long interval, which races module HTTP writes in bootstrap tests.

Avoid building the expected result with the same algorithm as production code.

## Migration and CI

Evolve existing tests **opportunistically** when touching an area (hand stubs → gomock, raw SQL seed → fixtures, style alignment). Do not require a big-bang rewrite of the suite.

Run unit tests by default (`go test ./...` from `backend/`). Run integration tests in a separate pass (`go test -tags=integration ./...`) when touching integration paths or before merge. After backend test or code changes, also run `go test -race ./...` locally for important changes; documentation-only edits do not require rerunning the Go suites.

For coverage comparisons, instrument the same production packages before and after, including code reached through HTTP integration tests; exclude testkit helpers and report remaining gaps.

Do not change production logic merely to satisfy tests; document discovered bugs separately.

Phase checklist, suite baseline, and next-session prompt live in [`docs/runbooks/backend-testing-handoff.md`](../runbooks/backend-testing-handoff.md) — not in this pattern.

## Glossary alignment

Use root `GLOSSARY.md` in scenario names and assertions (**Entry**, **Source**, **Feed** as the ranked Entry stream / `GET /api/v1/feed`, **Fetch Job**, **Saved**, …). Do not call an RSS document a Feed in product-language test titles.
