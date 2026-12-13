# Plot

A starter full-stack template: Go modular-monolith backend, React + TypeScript frontend, SQLite persistence, and JWT login. It carries one end-to-end example module — **Notes** — showing every layer of the house style, ready to be copied for real modules.

## Features

- **Notes example module** — create, read, update, and delete Notes end to end: domain, service, repository port, SQLite adapter, HTTP adapter, migration, tests, and a React feature page.
- **Login** — JWT access tokens with rotating refresh tokens and Session revocation.
- **OpenAPI-first API client** — the HTTP contract is annotated in Go, generated into `swagger.json`, and typed into the frontend wire client.
- **Local persistence** — SQLite with Goose migrations.

## Quick start

Run commands from the repository root. You need Node.js compatible with Vite (20.19+ or 22.12+), pnpm, and Docker Compose. Local backend development requires Go 1.25+ and Make.

Start the application with Docker Compose (set `PLOT_PASSWORD` and `PLOT_JWT_SECRET` in your shell or a root `.env` file first):

```bash
docker compose up -d --build
curl -f http://localhost:8080/healthz
```

The image applies Goose migrations and serves the app at **http://localhost:8080/**. SQLite data persists in `backend/data/plot.db` on the host. Sign in with the configured username and password.

For frontend development with hot reload, start Vite separately (the dev server proxies `/api` to `http://localhost:8080`):

```bash
cd frontend
pnpm install
pnpm dev
```

Open **http://localhost:3000/**.

### Run the backend without Docker

```bash
make backend:migrate
make backend:dev
```

Both default to `backend/data/plot.db`. For `make backend:dev`, copy `backend/.env.example` to `backend/.env` — the Makefile loads it before starting the API.

## Configuration

The backend reads environment variables; defaults are in [backend/.env.example](backend/.env.example). For Docker, configure the service environment in [docker-compose.yml](docker-compose.yml).

| Variable | Default | Purpose |
| --- | --- | --- |
| `DATABASE_PATH` | `data/plot.db` | SQLite path relative to the backend working directory; Compose uses `/data/plot.db` |
| `HTTP_ADDR` | `:8080` | HTTP listen address |
| `WEB_ROOT` | _(empty)_ | Frontend build directory; the release image sets `/app/web` |
| `PLOT_USERNAME` | _(required)_ | Login username |
| `PLOT_PASSWORD` | _(required)_ | Login password |
| `PLOT_JWT_SECRET` | _(required)_ | HS256 secret for access JWTs |
| `PLOT_ACCESS_TTL` | `15m` | Access token lifetime |
| `PLOT_REFRESH_TTL` | `168h` | Refresh token / Session lifetime |
| `PLOT_API_KEY` | _(empty)_ | Optional shared Bearer for `/api/v1` (scripts); empty = JWT login only. Also gates `/mcp` — empty means `/mcp` is not mounted at all |
| `VITE_API_PROXY_TARGET` | `http://localhost:8080` | Backend target for the Vite development proxy |
| `VITE_API_BASE_URL` | `/api/v1` | Frontend API base URL |
| `VITE_PLOT_API_KEY` | _(empty)_ | Optional: same secret as `PLOT_API_KEY` for non-login clients |

## Connecting an AI agent over MCP

When `PLOT_API_KEY` is set, the backend exposes the task board to AI agents over MCP at `<host>/mcp` (Streamable HTTP, stateless, JSON responses). The endpoint is gated by the same Bearer secret as `/api/v1`: send `Authorization: Bearer $PLOT_API_KEY`. If `PLOT_API_KEY` is empty, `/mcp` is not mounted at all.

Generic client configuration (TOML, e.g. Codex):

```toml
[mcp_servers.plot]
url = "<host>/mcp"
authorization = "Bearer <PLOT_API_KEY>"
```

Or with any client that supports headers (e.g. Claude Code `claude mcp add`):

```json
{
  "type": "http",
  "url": "<host>/mcp",
  "headers": { "Authorization": "Bearer <PLOT_API_KEY>" }
}
```

Available tools: `list_projects`, `list_tasks` (filters + `q` search), `get_task` (returns the ancestor chain, child tasks, and comments), `create_task`, `update_task`, and `add_comment`. MCP calls act as the AGENT actor: they cannot set `ready_for_agent` or close a task (`DONE`/`WONTFIX`) — those stay human-only in the Web UI, and the tool schemas omit them entirely.

## Development

To enable the Git hooks, install [Lefthook](https://lefthook.dev/install/) and run `make hooks` from the repository root. Install frontend dependencies with `cd frontend && pnpm install` before committing frontend changes. When matching files are staged, the pre-commit hook checks backend formatting, lint, architecture, and OpenAPI consistency, and runs Biome and unit tests on the matching frontend files.

| Task | Command |
| --- | --- |
| Start frontend after installing dependencies | `make frontend` |
| Run backend with `.env` loaded | `make backend:dev` |
| Build backend binary | `make backend:build` |
| Run backend tests | `make backend:test` |
| Apply migrations | `make backend:migrate` |
| Roll back one migration | `make backend:migrate-down` |
| Regenerate OpenAPI from Go annotations | `make backend:openapi` |
| Build frontend | `cd frontend && pnpm build` |
| Run frontend tests | `cd frontend && pnpm test` |
| Check frontend lint and formatting | `cd frontend && pnpm check` |

## Architecture

```text
plot/
├── frontend/          # React + TypeScript, Vite, TanStack Router/Query, Tailwind CSS
├── backend/           # Go modular monolith with hexagonal ports and adapters
│   ├── cmd/api/       # HTTP API
│   ├── internal/      # auth and notes modules plus platform code
│   ├── migrations/    # Goose SQL migrations
│   └── data/          # Persistent local SQLite database
└── docs/              # Architecture decisions, patterns, and agent guidance
```

The backend uses Gin, SQLite, and Goose. API resources live under `/api/v1/auth` and `/api/v1/notes`; see `backend/internal/platform/apidocs/swagger.json`.

To add a module, copy `backend/internal/modules/notes` and follow [docs/patterns/module-scaffold.md](docs/patterns/module-scaffold.md).

## Project documentation

- [Domain glossary](GLOSSARY.md) — Note and Session terminology.
- [Architecture decisions](docs/adr/) — module boundaries and SQLite deployment.
- [Backend patterns](docs/patterns/) — implementation conventions.
