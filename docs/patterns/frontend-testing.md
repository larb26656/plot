# Frontend testing pattern

Test observable user behavior as independent business scenarios. Use the domain vocabulary in `GLOSSARY.md`. Prefer readable tests to coverage targets. Do not change product behavior merely to satisfy tests.

## Test layers

| Change | Default test kind | Boundary |
| --- | --- | --- |
| Pure transforms, validation, small isolated component logic | Vitest unit/component | Public function or component |
| Navigation, page interaction, loading, errors, user-visible state | Browser integration | Playwright with HTTP API mocked |
| Production frontend, backend and persistence working together | Real E2E | Real system; designed separately |
| Domain selection, persistence and watermark correctness | Backend tests | See [backend testing](testing.md) |

Browser integration is the primary frontend regression layer. Mock HTTP, not React hooks, queries, or state. It cannot prove real API compatibility, authentication, or persistence. Keep mocks aligned with the OpenAPI contract and generated types where practical.

## Scenario ownership

| Scenario | Owns the proof |
| --- | --- |
| Source Story selection and Seen watermark rules | Backend tests |
| Displaying Story responses and navigating to Source Feed | Browser integration |
| Sending the loaded watermark, and UI after success or failure | Browser integration |
| Full system contract and persistence | Real E2E, when introduced |

A second layer should prove a distinct concern, not repeat a scenario matrix. Existing tests can evolve opportunistically; do not migrate everything at once.

## Browser test structure

Specs describe one primary behavior per case with `// Arrange`, `// Act`, and `// Assert`; multiple assertions may prove one outcome. Keep important user actions and assertions visible. Page Objects own locators and interactions; reusable UI can be composed as Component Objects. Bind static locators to public `readonly` properties in constructors; use methods for parameterized locators. Keep mock API concerns separate so Page Objects can serve future E2E tests. Provide shared dependencies via Playwright fixtures and fresh mutable data per test.

Prefer role and accessible name, then label or meaningful text, then test IDs where needed. Avoid selectors coupled to CSS or DOM structure. Mock only expected application API calls and fail clearly on unexpected calls. Use explicit deterministic data, auto-wait and retrying assertions; do not use fixed sleeps. Keep traces on failure. Cover mobile behavior when relevant without duplicating the entire matrix.

## Browser API mocks

Use MSW with its Playwright integration for browser API mocks. Provide the network fixture through the shared Playwright fixture, keeping handlers separate from Page Objects. The existing Playwright route-based mocks can migrate as the affected tests are changed.

- Provide shared default handlers only for ordinary requests needed to render the page, with deterministic baseline responses. A spec overrides a handler with `network.use(...)` when its response matters to the scenario.
- Keep scenario-specific identifiers, watermarks, and state transitions in the spec or an explicitly selected scenario helper, rather than making them global defaults. Keep the relevant setup visible to readers of the test.
- Create mutable state and handlers that capture it per test. For stateful flows, handlers may update that state as requests arrive; never share it between tests.
- Capture request data when the scenario needs to verify what the UI sent. Continue to assert visible behavior through the UI and use retrying assertions for asynchronous effects.
- Fail the test clearly for unexpected application API requests. Ensure the fixture's handling of unhandled requests enforces this without blocking unrelated page resources.
- Keep response envelopes and payloads consistent with the API contract; use generated OpenAPI types where practical. Mocked browser tests do not establish compatibility with the real backend.

### Example

The shared fixture provides `network` and default handlers. A spec overrides the response relevant to its scenario:

```ts
import { http, HttpResponse } from "msw";
import { expect, test } from "../fixtures/browser";

test("shows a Source Story", async ({ network, feedPage }) => {
  // Arrange
  network.use(
    http.get("*/api/v1/source-stories", () =>
      HttpResponse.json({
        success: true,
        data: [{ id: "news", name: "Quiet Source" }],
      }),
    ),
  );

  // Act
  await feedPage.open();

  // Assert
  await expect(feedPage.stories.story("Quiet Source")).toBeVisible();
});
```

## Running

From `frontend/`: `pnpm test` runs Vitest, `pnpm typecheck` checks TypeScript including browser tests, and `pnpm test:browser` runs browser integration. Install Chromium first with `pnpm exec playwright install chromium`. CI installs browser dependencies and runs the browser suite on PRs; Lefthook runs it on frontend changes before push. Browser integration does not require a backend.
