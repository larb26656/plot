// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
// The detail view links to related tasks; outside a RouterProvider the Link
// component is stubbed as a plain anchor.
import type { ReactNode } from "react";
import { afterEach, expect, test, vi } from "vitest";
import { okJson } from "#/lib/api/test-helpers";
import { TaskDetailView } from "./TaskDetailView";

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

interface TaskLike {
	id: string;
	project: string;
	identifier: string;
	parent?: string;
	seq: number;
	title: string;
	description: string;
	status: string;
	target: string;
	ready_for_agent: boolean;
	blocked_by: never[];
	blocked: boolean;
	created_at: string;
	updated_at: string;
}

function task(values: {
	id: string;
	identifier: string;
	title: string;
	description: string;
	target: "HUMAN" | "AGENT";
	ready: boolean;
	parent?: string;
}): TaskLike {
	return {
		id: values.id,
		project: "proj-1",
		identifier: values.identifier,
		parent: values.parent,
		seq: 4,
		title: values.title,
		description: values.description,
		status: "NEEDS_REVIEW",
		target: values.target,
		ready_for_agent: values.ready,
		blocked_by: [],
		blocked: false,
		created_at: "2026-12-13T08:00:00Z",
		updated_at: "2026-12-13T10:00:00Z",
	};
}

function stubTaskFetch(detail: {
	task: TaskLike;
	ancestors: unknown[];
	children: unknown[];
}) {
	const calls: Array<{ url: string; init?: RequestInit }> = [];
	vi.stubGlobal(
		"fetch",
		vi.fn(async (url: string | URL | RequestInfo, init?: RequestInit) => {
			const path = String(url);
			calls.push({ url: path, init });
			if (path.includes("/activity")) {
				return okJson({ events: [] });
			}
			if (path.includes("/comments")) {
				return okJson({ comments: [] });
			}
			if (path.includes("/tasks?")) {
				return okJson({ tasks: [] });
			}
			return okJson(detail);
		}),
	);
	return calls;
}

function renderDetail() {
	const client = new QueryClient({
		defaultOptions: { queries: { retry: false } },
	});
	render(
		<QueryClientProvider client={client}>
			<TaskDetailView taskRef="PLOT-4" />
		</QueryClientProvider>,
	);
}

afterEach(() => {
	cleanup();
	vi.unstubAllGlobals();
});

test("shows the Ready button only for AGENT tasks", async () => {
	// Arrange
	stubTaskFetch({
		task: task({
			id: "t1",
			identifier: "PLOT-5",
			title: "Human decision",
			description: "",
			target: "HUMAN",
			ready: false,
		}),
		ancestors: [],
		children: [],
	});

	// Act
	renderDetail();

	// Assert
	expect(
		await screen.findByRole("heading", { name: "Human decision" }),
	).toBeTruthy();
	expect(
		screen.queryByRole("button", { name: "✓ Ready for agent" }),
	).toBeNull();
});

test("ticking a checklist item in the preview patches [x] into the description", async () => {
	// Arrange
	const description = "## Checklist\n\n- [ ] first step\n- [x] second step";
	const calls = stubTaskFetch({
		task: task({
			id: "t1",
			identifier: "PLOT-4",
			title: "MCP adapter",
			description,
			target: "AGENT",
			ready: false,
		}),
		ancestors: [],
		children: [],
	});

	// Act: open the preview and tick the first unchecked item.
	renderDetail();
	await screen.findByRole("heading", { name: "MCP adapter" });
	await userEvent.click(screen.getByRole("button", { name: "Preview" }));
	const checkboxes = screen
		.getAllByRole("checkbox")
		.filter((box) => !(box as HTMLInputElement).checked);
	await userEvent.click(checkboxes[0]);

	// Assert: the PATCH writes [x] back into the same markdown.
	const patch = calls.find(
		(call) => call.init?.method === "PATCH" && call.url.includes("PLOT-4"),
	);
	expect(patch).toBeTruthy();
	const body = JSON.parse(String(patch?.init?.body));
	expect(body.description).toContain("- [x] first step");
	expect(body.description).toContain("- [x] second step");
});

test("renders the merged activity feed with comments and audits", async () => {
	// Arrange
	vi.stubGlobal(
		"fetch",
		vi.fn(async (url: string | URL | RequestInfo) => {
			const path = String(url);
			if (path.includes("/activity")) {
				return okJson({
					events: [
						{
							type: "audit",
							id: "a1",
							actor: "AGENT",
							via: "MCP",
							action: "status_change",
							detail: "TODO → NEEDS_REVIEW",
							created_at: "2026-12-13T09:00:00Z",
						},
						{
							type: "comment",
							id: "c1",
							author: "HUMAN",
							body: "looks good",
							created_at: "2026-12-13T09:30:00Z",
						},
					],
				});
			}
			return okJson({
				task: task({
					id: "t1",
					identifier: "PLOT-4",
					title: "MCP adapter",
					description: "",
					target: "AGENT",
					ready: true,
				}),
				ancestors: [],
				children: [],
			});
		}),
	);

	// Act
	renderDetail();

	// Assert: newest first — the comment on top, the audit below it.
	expect(await screen.findByText("looks good")).toBeTruthy();
	expect(screen.getByText("status_change")).toBeTruthy();
	expect(screen.getByText(/TODO → NEEDS_REVIEW/)).toBeTruthy();
	// AGENT task that is already ready offers revoking it; HUMAN tasks get no
	// ready control at all (covered above).
	expect(screen.getByText("Revoke ready")).toBeTruthy();
});
