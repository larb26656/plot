import { type QueryClient, useQueryClient } from "@tanstack/react-query";
import { useEffect } from "react";
import { type BoardEvent, isApiError, streamBoardEvents } from "#/lib/api";
import { refreshSession } from "#/lib/auth/session";
import { projectKeys, taskKeys } from "#/lib/query-keys";

const RECONNECT_DELAYS_MS = [1_000, 2_000, 4_000, 8_000, 15_000, 30_000];
// A connection that lasted this long counts as healthy again, so the
// backoff restarts from the beginning on the next drop.
const HEALTHY_STREAM_MS = 30_000;

// Promise.withResolvers needs lib ES2024; the repo targets ES2022.
function delay(ms: number): Promise<void> {
	return new Promise((resolve) => {
		setTimeout(resolve, ms);
	});
}

/**
 * invalidateBoardEvent refetches every query the event affects:
 * the board list and kanban views of the event's project, and the open
 * task detail page with its activity feed. It is a pure function over the
 * query client so tests can assert the exact keys.
 */
export function invalidateBoardEvent(
	queryClient: QueryClient,
	event: BoardEvent,
): void {
	if (event.kind === "project_created") {
		void queryClient.invalidateQueries({ queryKey: projectKeys.all });
		return;
	}
	// Board list + kanban share the project's task-list keys. TanStack
	// matches key prefixes element-wise, so a partial filter object never
	// matches; select the project's lists by predicate instead. TaskDetailView
	// keys its list by the project UUID, the board pages by the project code,
	// so either shape must match.
	void queryClient.invalidateQueries({
		queryKey: taskKeys.all,
		predicate: (query: { queryKey: readonly unknown[] }) => {
			const [kind, filters] = query.queryKey;
			return (
				kind === "tasks" &&
				typeof filters === "object" &&
				filters !== null &&
				!Array.isArray(filters) &&
				"project" in filters &&
				(filters.project === event.project_code ||
					filters.project === event.project_id)
			);
		},
	});
	// The open task detail page and its activity are keyed by reference
	// (the identifier from the URL, or the UUID for direct links).
	for (const ref of [event.task_identifier, event.task_id]) {
		if (!ref) {
			continue;
		}
		void queryClient.invalidateQueries({ queryKey: taskKeys.detail(ref) });
		void queryClient.invalidateQueries({ queryKey: taskKeys.comments(ref) });
		void queryClient.invalidateQueries({ queryKey: taskKeys.activity(ref) });
	}
}

/**
 * useBoardEvents keeps the open board and task pages live: it holds one
 * SSE connection to the backend and invalidates affected TanStack Query
 * keys on every board mutation, whether it came from the Web UI or MCP.
 */
export function useBoardEvents(): void {
	const queryClient = useQueryClient();
	useEffect(() => {
		const controller = new AbortController();
		let cancelled = false;
		void (async () => {
			for (let attempt = 0; !cancelled; attempt++) {
				const startedAt = Date.now();
				try {
					await streamBoardEvents(
						(event) => invalidateBoardEvent(queryClient, event),
						controller.signal,
					);
				} catch (error) {
					if (cancelled || controller.signal.aborted) {
						return;
					}
					if (isApiError(error) && error.status === 401) {
						// The access token may have expired mid-stream; a
						// refresh makes the next attempt succeed.
						await refreshSession();
					}
				}
				if (cancelled || controller.signal.aborted) {
					return;
				}
				if (Date.now() - startedAt > HEALTHY_STREAM_MS) {
					attempt = 0;
				}
				await delay(
					RECONNECT_DELAYS_MS[
						Math.min(attempt, RECONNECT_DELAYS_MS.length - 1)
					],
				);
			}
		})();
		return () => {
			cancelled = true;
			controller.abort();
		};
	}, [queryClient]);
}
