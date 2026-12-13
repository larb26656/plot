// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
// Board rows link to the task detail page; stub the router Link outside a
// RouterProvider.
import type { ReactNode } from "react";
import { afterEach, expect, test, vi } from "vitest";
import { okJson } from "#/lib/api/test-helpers";
import { BoardPage } from "./BoardPage";

vi.mock("@tanstack/react-router", () => ({
	Link: ({
		children,
		className,
	}: {
		children: ReactNode;
		className?: string;
	}) => (
		<a href="/tasks/x" className={className}>
			{children}
		</a>
	),
}));

function task(values: {
	id: string;
	identifier: string;
	title: string;
	target: string;
	ready: boolean;
	blocked_by?: Array<{ identifier: string; status: string }>;
	parent?: string;
}) {
	return {
		id: values.id,
		project: "PLOT",
		identifier: values.identifier,
		parent: values.parent,
		seq: 1,
		title: values.title,
		description: "",
		status: "IN_PROGRESS",
		target: values.target,
		ready_for_agent: values.ready,
		blocked_by: values.blocked_by ?? [],
		blocked: (values.blocked_by ?? []).length > 0,
		created_at: "2026-01-01T00:00:00Z",
		updated_at: "2026-01-02T00:00:00Z",
	};
}

function renderBoard() {
	const client = new QueryClient({
		defaultOptions: { queries: { retry: false } },
	});
	render(
		<QueryClientProvider client={client}>
			<BoardPage code="PLOT" />
		</QueryClientProvider>,
	);
}

afterEach(() => {
	cleanup();
	vi.unstubAllGlobals();
});

test("renders the task list with badges and blocker chips", async () => {
	vi.stubGlobal(
		"fetch",
		vi.fn(async () =>
			okJson({
				tasks: [
					task({
						id: "t1",
						identifier: "PLOT-1",
						title: "Add SSE channel",
						target: "AGENT",
						ready: true,
					}),
					task({
						id: "t2",
						identifier: "PLOT-2",
						title: "Human work",
						target: "HUMAN",
						ready: false,
						blocked_by: [{ identifier: "PLOT-1", status: "IN_PROGRESS" }],
					}),
				],
			}),
		),
	);
	renderBoard();

	expect(await screen.findByText("PLOT-1")).toBeTruthy();
	expect(screen.getByText("Add SSE channel")).toBeTruthy();
	expect(screen.getAllByText("IN_PROGRESS").length).toBe(2);
	expect(screen.getByText("ready")).toBeTruthy();
	expect(screen.getByText("PLOT-1 ●")).toBeTruthy();
});

test("typing a query refetches with the q filter", async () => {
	const fetchCalls: string[] = [];
	vi.stubGlobal(
		"fetch",
		vi.fn(async (url: string | URL | RequestInfo) => {
			fetchCalls.push(String(url));
			return okJson({ tasks: [] });
		}),
	);
	renderBoard();

	await screen.findByText("Board — PLOT");
	const search = screen.getByRole("searchbox", { name: "Search tasks" });
	await userEvent.type(search, "sse");

	await vi.waitFor(() => {
		expect(fetchCalls.some((url) => url.includes("q=sse"))).toBe(true);
	});
});
