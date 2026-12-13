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

## Project

A named container of **Tasks**, addressed by an immutable unique `code` (e.g. `PLOT`) set once at creation. Created and managed only by the **user** on the Web UI.

Avoid: workspace, board, repository.

## Task

A unit of work that belongs to a **Project**, optionally nested under a parent Task (at most three levels). Has a Markdown description, a **Status**, an **Execution Target**, **Ready for Agent**, and may be **Blocked By** other Tasks.

Avoid: ticket, issue, item.

## Identifier

The permanent human- and agent-readable reference to a **Task**: `<PROJECT_CODE>-<sequence number>`, e.g. `PLOT-4`. Never changes, never reused after deletion; the UUID exists only for internal references.

Avoid: task code, key, slug.

## Status

Where a **Task** sits on the board: `BACKLOG`, `TODO`, `IN_PROGRESS`, `NEEDS_REVIEW`, `DONE`, `NEEDS_INFO`, or `WONTFIX`. Free transitions except that `DONE` and `WONTFIX` may only be set by the **user**.

Avoid: stage, column (columns merely render Status), triage label.

## Execution Target

Who is expected to do a **Task**: `HUMAN` or `AGENT`.

Avoid: assignee type, owner.

## Ready for Agent

The **user**'s approval that an AGENT-targeted **Task** may be picked up. Set only through the Web UI; a HUMAN-targeted Task can never be Ready for Agent; approval does not cascade to child Tasks.

Avoid: approved, dispatched, agent-ready.

## Blocked By

The **Tasks** a Task is waiting on. A blocker stops blocking once its **Status** is `DONE` or `WONTFIX`. Being stuck waiting on the **user** is `NEEDS_INFO`, not Blocked By.

Avoid: dependency, prerequisite.

## Comment

A Markdown note attached to a **Task**, authored by `HUMAN` or `AGENT` (told apart by credential, not by identity). Immutable in v1.

Avoid: reply, discussion thread.

## Audit Event

A system-recorded fact about one action on a **Task** or Project: who acted (HUMAN/AGENT), through which surface (Web UI or MCP), what changed. Rendered interleaved with **Comments** in the Activity feed; not readable through MCP in v1.

Avoid: changelog, history log, activity (that's the feed combining both).
