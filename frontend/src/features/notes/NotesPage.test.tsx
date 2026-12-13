// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";
import { failJson, okJson } from "#/lib/api/test-helpers";
import { NotesPage } from "./NotesPage";

function note(id: string, title: string, body = "") {
	return {
		id,
		title,
		body,
		created_at: "2026-01-01T00:00:00Z",
		updated_at: "2026-01-02T00:00:00Z",
	};
}

function renderPage() {
	const client = new QueryClient({
		defaultOptions: { queries: { retry: false } },
	});
	render(
		<QueryClientProvider client={client}>
			<NotesPage />
		</QueryClientProvider>,
	);
}

afterEach(() => {
	cleanup();
	vi.unstubAllGlobals();
});

test("renders the list of notes", async () => {
	vi.stubGlobal(
		"fetch",
		vi.fn(async () =>
			okJson({ notes: [note("note-1", "Grocery list", "Buy milk")] }),
		),
	);
	renderPage();
	expect(await screen.findByText("Grocery list")).toBeTruthy();
	expect(screen.getByText("Buy milk")).toBeTruthy();
	expect(
		screen.getByRole("button", { name: "Edit Grocery list" }),
	).toBeTruthy();
	expect(
		screen.getByRole("button", { name: "Delete Grocery list" }),
	).toBeTruthy();
});

test("creates a note through the dialog", async () => {
	const notes: Array<Record<string, string>> = [];
	vi.stubGlobal(
		"fetch",
		vi.fn(async (_url: string, init?: RequestInit) => {
			if (init?.method === "POST") {
				const values = JSON.parse(String(init.body));
				notes.push({ id: "note-1", ...values });
				return okJson({ id: "note-1", ...values }, undefined, 201);
			}
			return okJson({
				notes:
					notes.length === 0
						? []
						: [note("note-1", notes[0].title, notes[0].body ?? "")],
			});
		}),
	);
	renderPage();
	await screen.findByText("No notes yet");
	const user = userEvent.setup();
	await user.click(screen.getByRole("button", { name: "New note" }));
	await user.type(screen.getByLabelText("Title"), "Idea");
	await user.type(screen.getByLabelText("Body"), "Ship it");
	await user.click(screen.getByRole("button", { name: "Create note" }));
	expect(await screen.findByText("Idea")).toBeTruthy();
	expect(screen.getByText("Ship it")).toBeTruthy();
	expect(screen.queryByRole("dialog")).toBeNull();
});

test("edits a note through the dialog", async () => {
	let title = "Old title";
	vi.stubGlobal(
		"fetch",
		vi.fn(async (_url: string, init?: RequestInit) => {
			if (init?.method === "PATCH") {
				title = JSON.parse(String(init.body)).title;
				return okJson({ id: "note-1", ...JSON.parse(String(init.body)) });
			}
			return okJson({ notes: [note("note-1", title, "Old body")] });
		}),
	);
	renderPage();
	await screen.findByText("Old title");
	const user = userEvent.setup();
	await user.click(screen.getByRole("button", { name: "Edit Old title" }));
	expect((screen.getByLabelText("Title") as HTMLInputElement).value).toBe(
		"Old title",
	);
	await user.clear(screen.getByLabelText("Title"));
	await user.type(screen.getByLabelText("Title"), "New title");
	await user.click(screen.getByRole("button", { name: "Save changes" }));
	await screen.findByText("New title");
});

test("deletes a note", async () => {
	const deleted: string[] = [];
	vi.stubGlobal(
		"fetch",
		vi.fn(async (url: string, init?: RequestInit) => {
			if (init?.method === "DELETE") {
				deleted.push(url);
				return { ok: true, status: 204, json: async () => undefined };
			}
			return okJson({
				notes: deleted.length === 0 ? [note("note-1", "Temp note")] : [],
			});
		}),
	);
	renderPage();
	await screen.findByText("Temp note");
	await userEvent.click(
		screen.getByRole("button", { name: "Delete Temp note" }),
	);
	expect(await screen.findByText("No notes yet")).toBeTruthy();
	expect(deleted).toEqual(["/api/v1/notes/note-1"]);
});

test("shows the error state when loading fails", async () => {
	vi.stubGlobal(
		"fetch",
		vi.fn(async () => failJson(500, { code: "INTERNAL", message: "boom" })),
	);
	renderPage();
	expect(await screen.findByText("Could not load notes")).toBeTruthy();
	expect(screen.getByRole("button", { name: "Try again" })).toBeTruthy();
});

test("rejects an empty title in the dialog", async () => {
	vi.stubGlobal(
		"fetch",
		vi.fn(async () => okJson({ notes: [] })),
	);
	renderPage();
	await screen.findByText("No notes yet");
	const user = userEvent.setup();
	await user.click(screen.getByRole("button", { name: "New note" }));
	await user.click(screen.getByRole("button", { name: "Create note" }));
	expect(await screen.findByText("Please enter a title")).toBeTruthy();
});
