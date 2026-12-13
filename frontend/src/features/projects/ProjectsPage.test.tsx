// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";
import { okJson } from "#/lib/api/test-helpers";
import { ProjectsPage } from "./ProjectsPage";

function project(code: string, name: string) {
	return {
		id: `project-${code}`,
		code,
		name,
		created_at: "2026-01-01T00:00:00Z",
		updated_at: "2026-01-02T00:00:00Z",
	};
}

vi.mock("@tanstack/react-router", async (importOriginal) => {
	const actual = (await importOriginal()) as Record<string, unknown>;
	return {
		...actual,
		// biome-ignore lint/a11y/useValidAnchor: test stub without navigation
		Link: ({ children }: { children: React.ReactNode }) => <a>{children}</a>,
	};
});

function renderPage() {
	const client = new QueryClient({
		defaultOptions: { queries: { retry: false } },
	});
	render(
		<QueryClientProvider client={client}>
			<ProjectsPage />
		</QueryClientProvider>,
	);
}

afterEach(() => {
	cleanup();
	vi.unstubAllGlobals();
});

test("renders the list of projects", async () => {
	vi.stubGlobal(
		"fetch",
		vi.fn(async () =>
			okJson({ projects: [project("PLOT", "Plot — task board + MCP")] }),
		),
	);
	renderPage();

	expect(await screen.findByText(/task board \+ MCP/)).toBeTruthy();
	expect(screen.getByText("PLOT")).toBeTruthy();
});

test("creates a project through the dialog and locks the code on submit", async () => {
	const created: Array<Record<string, string>> = [];
	let lockedChecked = false;
	vi.stubGlobal(
		"fetch",
		vi.fn(async (_url: string, init?: RequestInit) => {
			if (init?.method === "POST") {
				const values = JSON.parse(String(init.body));
				created.push(values);
				// The code input must be disabled while the create request runs.
				lockedChecked = (screen.getByLabelText("Code") as HTMLInputElement)
					.disabled;
				return okJson(project(values.code, values.name), undefined, 201);
			}
			return okJson({ projects: created.map((p) => project(p.code, p.name)) });
		}),
	);
	renderPage();

	const newProjectButtons = await screen.findAllByRole("button", {
		name: "New project",
	});
	await userEvent.click(newProjectButtons[newProjectButtons.length - 1]);
	await userEvent.type(screen.getByLabelText("Code"), "PLOT");
	await userEvent.type(screen.getByLabelText("Name"), "Plot");
	await userEvent.click(screen.getByRole("button", { name: "Create project" }));

	await vi.waitFor(() => expect(created.length).toBe(1));
	expect(created[0]).toEqual({ code: "PLOT", name: "Plot" });
	expect(lockedChecked).toBe(true);
});
