# ADR 0011 — Context-based transaction propagation

Cross-module atomic writes previously threaded an opaque `Transaction` through `WithTx` / `Transactional*` APIs on modules and repositories. That leaked persistence binding into provider contracts and required every participant to be rebound explicitly.

We centralize transaction management in `platform/database`: `WithinTransaction` stores the active transaction on `context.Context`, nested calls join the outer transaction (no independent begin; required under SQLite `MaxOpenConns=1`), and repository adapters use a shared `Executor` that resolves the ambient transaction or falls back to the pool. `AfterCommit` registers side effects that run only after the outermost successful commit.

Module public APIs stay free of transaction-binding methods. Orchestrators (`sourcelifecycle`) and intra-module multi-write owners (`auth`) still open explicit boundaries via `Transactor.WithinTransaction`.
