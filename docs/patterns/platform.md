# Platform (Shared Kernel)

Shared packages available to every module — **small and free of domain-specific business rules**.

```
internal/platform/
  apperr/       # typed application errors
  database/     # SQLite pool, Executor, WithinTransaction, AfterCommit
  http/         # Gin binding, response envelopes, error middleware, pagination
```

## `apperr`

See the [application error pattern](./errors.md) for shared and module-specific error definitions.

## `database`

- `NewPool(ctx, databasePath)` — opens a SQLite file, pings it, and configures the busy timeout and foreign keys (`MaxOpenConns=1`).
- `Executor` — `ExecContext` / `QueryContext` / `QueryRowContext` against the ambient transaction on `ctx`, or the pool when none is active.
- `WithinTransaction(ctx, fn)` — begins a transaction, stores it on `ctx`, runs `fn`, and commits on success. Nested calls join the outer transaction (no new begin). A deferred rollback runs if `fn` returns an error or panics (panic then continues; HTTP recovery handles request panics).
- `AfterCommit(ctx, fn)` — registers a hook that runs after the outermost successful commit (FIFO). Returns an error when called outside a transaction. Hook failures are logged and ignored; later hooks still run.
- Cross-module use cases call `WithinTransaction` and invoke provider APIs on that context; they do not pass transaction handles. See [ADR 0011](../adr/0011-transaction-propagation.md).

## `http` (package `httpx`)

- Independent of any module.
- `ErrorMiddleware` uses `errors.As` to find an `*apperr.AppError` and map it to an HTTP error response.
- Unexpected failures (HTTP 500) keep a generic client body and are logged with `slog` (`method`, `path`, `error`, optional `request_id` / `cause`) for investigation.

## Bootstrap vs platform

| `platform` | `bootstrap` |
|------------|-------------|
| Reusable primitives | Assembles this application's dependency graph |
| Has no knowledge of Product or Order | Creates repositories, services, and handlers, and mounts routes |

`cmd/api/main.go` only sets up the signal context and calls `bootstrap.Run`.
