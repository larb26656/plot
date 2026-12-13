# MCP server embedded in the backend binary

The board's MCP surface must share business logic with the Web UI with no drift, in a single-user app served by one Go binary and one SQLite file. Following the pattern proven in my-feed, the MCP server is embedded in the backend process at `/mcp` (official Go SDK, stateless Streamable HTTP), and each module registers tools through `adapter/mcp` that call the concrete service layer directly — no separate server process, no REST round-trips, no mockable service interface introduced just for MCP. The endpoint is gated by the same `Authenticate(jwtSecret, apiKey)` middleware as `/api/v1` and is not mounted at all when the API key is empty, since the server cannot tell individual agents apart.

## Considered Options

- Separate MCP server process calling the REST API — rejected: two deployments, and "one business logic" would hold only as long as the REST API happens to cover every tool.
- Free-form triage tags — rejected: see ADR-0013 for why state lives on typed axes instead.
