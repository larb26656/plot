// @vitest-environment jsdom
import {
	QueryCache,
	QueryClient,
	QueryClientProvider,
} from "@tanstack/react-query";
import { renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, test, vi } from "vitest";
import type { BoardEvent } from "#/lib/api";
import { streamBoardEvents } from "#/lib/api";
import { projectKeys, taskKeys } from "#/lib/query-keys";
import { invalidateBoardEvent, useBoardEvents } from "./useBoardEvents";

vi.mock("#/lib/api", () => ({
	isApiError: (error: unknown) => error instanceof Error && "status" in error,
	streamBoardEvents: vi.fn(),
}));

function boardEvent(values: Partial<BoardEvent>): BoardEvent {
	return {
		project_id: "11111111-1111-1111-1111-111111111111",
		project_code: "PLOT",
		task_id: "22222222-2222-2222-2222-222222222222",
		task_identifier: "PLOT-4",
		kind: "status_change",
		actor: "AGENT",
		via: "MCP",
		at: "2026-12-13T09:00:00Z",
		...values,
	};
}

let queryClient: QueryClient;

function seededKey(key: readonly unknown[]) {
	queryClient.setQueryData(key, { seeded: true });
}

function invalidated(key: readonly unknown[]): boolean {
	return queryClient.getQueryState(key)?.isInvalidated === true;
}

beforeEach(() => {
	vi.mocked(streamBoardEvents).mockReset();
	queryClient = new QueryClient({
		queryCache: new QueryCache(),
		defaultOptions: { queries: { retry: false } },
	});
});

describe("invalidateBoardEvent", () => {
	test("invalidates every list of the affected project, in both views", () => {
		seededKey(taskKeys.list({ project: "PLOT" }));
		seededKey(taskKeys.list({ project: "PLOT", q: "agent" }));
		seededKey(taskKeys.list({ project: "OTHER" }));
		seededKey(taskKeys.list({ q: "no-project-filter" }));

		invalidateBoardEvent(queryClient, boardEvent({}));

		expect(invalidated(taskKeys.list({ project: "PLOT" }))).toBe(true);
		expect(invalidated(taskKeys.list({ project: "PLOT", q: "agent" }))).toBe(
			true,
		);
		expect(invalidated(taskKeys.list({ project: "OTHER" }))).toBe(false);
		expect(invalidated(taskKeys.list({ q: "no-project-filter" }))).toBe(false);
	});

	test("matches the detail page's list keyed by the project UUID too", () => {
		// TaskDetailView keys its project task list by task.project (UUID).
		seededKey(
			taskKeys.list({
				project: "11111111-1111-1111-1111-111111111111",
			}),
		);

		invalidateBoardEvent(queryClient, boardEvent({}));

		expect(
			invalidated(
				taskKeys.list({
					project: "11111111-1111-1111-1111-111111111111",
				}),
			),
		).toBe(true);
	});

	test("invalidates the task detail page and its activity", () => {
		seededKey(taskKeys.detail("PLOT-4"));
		seededKey(taskKeys.comments("PLOT-4"));
		seededKey(taskKeys.activity("PLOT-4"));
		seededKey(taskKeys.detail("PLOT-1"));
		seededKey(taskKeys.activity("PLOT-1"));

		invalidateBoardEvent(queryClient, boardEvent({}));

		expect(invalidated(taskKeys.detail("PLOT-4"))).toBe(true);
		expect(invalidated(taskKeys.comments("PLOT-4"))).toBe(true);
		expect(invalidated(taskKeys.activity("PLOT-4"))).toBe(true);
		expect(invalidated(taskKeys.detail("PLOT-1"))).toBe(false);
		expect(invalidated(taskKeys.activity("PLOT-1"))).toBe(false);
	});

	test("matches the detail keys opened by UUID too", () => {
		seededKey(taskKeys.detail("22222222-2222-2222-2222-222222222222"));

		invalidateBoardEvent(queryClient, boardEvent({}));

		expect(
			invalidated(taskKeys.detail("22222222-2222-2222-2222-222222222222")),
		).toBe(true);
	});

	test("project_created invalidates the projects list, not task keys", () => {
		seededKey(projectKeys.all);
		seededKey(taskKeys.list({ project: "PLOT" }));

		invalidateBoardEvent(
			queryClient,
			boardEvent({
				kind: "project_created",
				task_id: undefined,
				task_identifier: undefined,
			}),
		);

		expect(invalidated(projectKeys.all)).toBe(true);
		expect(invalidated(taskKeys.list({ project: "PLOT" }))).toBe(false);
	});

	test("events from another project do not touch this project's keys", () => {
		seededKey(taskKeys.list({ project: "PLOT" }));
		seededKey(taskKeys.detail("PLOT-4"));

		invalidateBoardEvent(
			queryClient,
			boardEvent({ project_code: "OTHER", task_identifier: "OTHER-1" }),
		);

		expect(invalidated(taskKeys.list({ project: "PLOT" }))).toBe(false);
		expect(invalidated(taskKeys.detail("PLOT-4"))).toBe(false);
	});
});

describe("useBoardEvents", () => {
	test("streams an event and invalidates the affected keys", async () => {
		seededKey(taskKeys.list({ project: "PLOT" }));
		seededKey(taskKeys.detail("PLOT-4"));
		vi.mocked(streamBoardEvents).mockImplementation(async (onEvent) => {
			onEvent(boardEvent({}));
			// The stream stays open for the lifetime of the component.
			await new Promise<never>(() => {});
		});

		renderHook(() => useBoardEvents(), {
			wrapper: ({ children }) => (
				<QueryClientProvider client={queryClient}>
					{children}
				</QueryClientProvider>
			),
		});

		await waitFor(() => {
			expect(invalidated(taskKeys.list({ project: "PLOT" }))).toBe(true);
		});
		expect(invalidated(taskKeys.detail("PLOT-4"))).toBe(true);
	});
});
