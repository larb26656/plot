# Coding standards

For backend changes, review the patterns relevant to the changed code:

- [Architecture](docs/patterns/architecture.md): dependency direction, layer responsibilities, and transaction ownership.
- [Domain](docs/patterns/domain.md): invariants, factories, and transitions.
- [Application](docs/patterns/application.md): services, operation inputs, and cross-module use cases.
- [Persistence](docs/patterns/persistence.md): repository ports, transactions, and SQLite adapters.
- [HTTP](docs/patterns/http.md): Gin routes, request and response DTOs, and pagination.
- [Errors](docs/patterns/errors.md): typed errors, wrapping, and translation.
- [Platform](docs/patterns/platform.md): shared backend primitives.
- [Testing](docs/patterns/testing.md): test structure and boundaries.
- [Module scaffold](docs/patterns/module-scaffold.md): new modules and bootstrap wiring.

For frontend changes, see [frontend/AGENTS.md](frontend/AGENTS.md) for state, forms, and UI component conventions.
