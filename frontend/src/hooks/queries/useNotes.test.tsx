// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, expect, test, vi } from "vitest";
import { failJson, okJson } from "#/lib/api/test-helpers";
import { noteKeys } from "#/lib/query-keys";
import {
	useCreateNote,
	useDeleteNote,
	useNotes,
	useUpdateNote,
} from "./useNotes";

afterEach(() => vi.unstubAllGlobals());

function createWrapper() {
	const client = new QueryClient({
		defaultOptions: { queries: { retry: false } },
	});
	const wrapper = ({ children }: { children: ReactNode }) => (
		<QueryClientProvider client={client}>{children}</QueryClientProvider>
	);
	return { client, wrapper };
}

test("lists notes from the envelope", async () => {
	const fetchMock = vi.fn(async () =>
		okJson({
			notes: [
				{
					id: "note-1",
					title: "First note",
					body: "Hello",
					created_at: "2026-01-01T00:00:00Z",
					updated_at: "2026-01-01T00:00:00Z",
				},
			],
		}),
	);
	vi.stubGlobal("fetch", fetchMock);
	const { wrapper } = createWrapper();
	const { result } = renderHook(() => useNotes(), { wrapper });
	await waitFor(() => expect(result.current.isSuccess).toBe(true));
	expect(result.current.data?.map((note) => note.title)).toEqual([
		"First note",
	]);
});

test("creates a note and refreshes the list", async () => {
	const fetchMock = vi.fn(async (_url: string, init?: RequestInit) => {
		if (init?.method === "POST") return okJson({}, undefined, 201);
		return okJson({ notes: [] });
	});
	vi.stubGlobal("fetch", fetchMock);
	const { client, wrapper } = createWrapper();
	client.setQueryData(noteKeys.all, []);
	const { result } = renderHook(() => useCreateNote(), { wrapper });
	result.current.mutate({ title: "New note", body: "" });
	await waitFor(() => expect(result.current.isSuccess).toBe(true));
	const post = fetchMock.mock.calls.find(([, init]) => init?.method === "POST");
	expect(JSON.parse(String(post?.[1]?.body))).toEqual({
		title: "New note",
		body: "",
	});
});

test("updates a note via PATCH", async () => {
	const fetchMock = vi.fn(async (_url: string, init?: RequestInit) =>
		init?.method === "PATCH" ? okJson({}) : okJson({ notes: [] }),
	);
	vi.stubGlobal("fetch", fetchMock);
	const { wrapper } = createWrapper();
	const { result } = renderHook(() => useUpdateNote(), { wrapper });
	result.current.mutate({
		id: "note-1",
		values: { title: "Renamed", body: "Updated" },
	});
	await waitFor(() => expect(result.current.isSuccess).toBe(true));
	expect(fetchMock).toHaveBeenCalledWith(
		"/api/v1/notes/note-1",
		expect.objectContaining({ method: "PATCH" }),
	);
});

test("deletes a note and surfaces API errors", async () => {
	const fetchMock = vi.fn(async (_url: string, init?: RequestInit) =>
		init?.method === "DELETE"
			? failJson(404, { code: "NOTE_NOT_FOUND" })
			: okJson({ notes: [] }),
	);
	vi.stubGlobal("fetch", fetchMock);
	const { wrapper } = createWrapper();
	const { result } = renderHook(() => useDeleteNote(), { wrapper });
	result.current.mutate("note-1");
	await waitFor(() => expect(result.current.isError).toBe(true));
	expect(fetchMock).toHaveBeenCalledWith(
		"/api/v1/notes/note-1",
		expect.objectContaining({ method: "DELETE" }),
	);
});
