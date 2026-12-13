// @vitest-environment jsdom
// The leading "-" keeps TanStack Router from treating this test as a route.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
	createMemoryHistory,
	createRouter,
	RouterProvider,
} from "@tanstack/react-router";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { okJson } from "#/lib/api/test-helpers";
import { clearTokens, setTokens } from "#/lib/auth/tokens";
import { routeTree } from "#/routeTree.gen";

beforeEach(() => {
	setTokens("access-token", "refresh-token");
	vi.stubGlobal("scrollTo", vi.fn());
	const style = document.createElement("style");
	style.dataset.viewport = "layout";
	// jsdom does not apply Tailwind breakpoints, so these rules stand in for
	// `hidden md:block` (sidebar) and `md:hidden` (mobile dock).
	style.textContent = `
		html[data-viewport="mobile"] .hidden { display: none !important; }
		html[data-viewport="desktop"] .hidden.md\\:block { display: block !important; }
		html[data-viewport="desktop"] .md\\:hidden { display: none !important; }
	`;
	document.head.appendChild(style);
	vi.stubGlobal(
		"fetch",
		vi.fn(async () => okJson({ projects: [] })),
	);
});

afterEach(() => {
	cleanup();
	clearTokens();
	document.documentElement.removeAttribute("data-viewport");
	document.querySelector("[data-viewport='layout']")?.remove();
	vi.unstubAllGlobals();
	vi.restoreAllMocks();
});

function renderAt(path: string) {
	const router = createRouter({
		routeTree,
		history: createMemoryHistory({ initialEntries: [path] }),
	});
	const client = new QueryClient({
		defaultOptions: { queries: { retry: false } },
	});
	render(
		<QueryClientProvider client={client}>
			<RouterProvider router={router} />
		</QueryClientProvider>,
	);
	return router;
}

function setViewport(viewport: "mobile" | "desktop") {
	document.documentElement.dataset.viewport = viewport;
}

function mainNavigation() {
	return screen.queryAllByRole("navigation", { name: "Main navigation" });
}

test("shows the shell on the projects index", async () => {
	const router = renderAt("/projects");

	expect(await screen.findByText("No projects yet")).toBeTruthy();
	await waitFor(() => expect(router.state.location.pathname).toBe("/projects"));

	setViewport("mobile");
	expect(screen.queryByRole("complementary")).toBeNull();
	expect(mainNavigation()).toHaveLength(1);
	setViewport("desktop");
	expect(screen.getByRole("complementary")).toBeTruthy();
	expect(mainNavigation()).toHaveLength(1);
});

test("hides the shell on the login route", async () => {
	clearTokens();
	const router = renderAt("/login");

	expect(await screen.findByRole("heading", { name: "Sign in" })).toBeTruthy();
	await waitFor(() => expect(router.state.location.pathname).toBe("/login"));
	for (const viewport of ["mobile", "desktop"] as const) {
		setViewport(viewport);
		expect(screen.queryByRole("complementary")).toBeNull();
		expect(mainNavigation()).toHaveLength(0);
	}
});
