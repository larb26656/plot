# Glossary

Terms used across the Plot codebase. Use these words; avoid the listed synonyms.

## Note

A single saved item with a `title` (required, at most 200 characters) and an optional Markdown `body`. The example module that demonstrates every backend and frontend layer.

Avoid: memo, document, snippet.

## Session

One login of the **user** on a particular client. Owns rotating opaque refresh tokens; revocation ends it.

Avoid: login record, token grant.

## Access token

Short-lived HS256 JWT issued at login or refresh; identifies the user as its subject.

## Refresh token

Opaque credential stored only as a SHA-256 hash. Rotated on every use; reusing a replaced token revokes the whole Session.

## Migration

A Goose SQL file under `backend/migrations/` that moves the SQLite schema forward (or one step back).

## Module

A self-contained unit under `backend/internal/modules/` with `api`, `domain`, `repository`, `service`, and `adapter` packages. The public boundary for other modules is the `api` package.
