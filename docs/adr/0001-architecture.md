# ADR 0001 — Modular monolith + hexagonal

## Status

Accepted

## Context

My feed backend needs clear module boundaries without splitting into microservices yet.

## Decision

- Go modular monolith with hexagonal ports & adapters
- No ORM, no message broker at init
- Domain does not import adapters; modules must not import another module's `adapter/sqlite`
- Repository ports expose explicit operations; adapters use the platform `Executor` (ambient transaction from context, or the pool)
- Cross-module use cases orchestrate via provider API contracts inside `WithinTransaction` (see [ADR 0011](./0011-transaction-propagation.md))
- Business errors use `platform/apperr`
- Money is `int64` minor units when introduced

Patterns live in `docs/patterns/`.
