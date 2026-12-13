import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { Note } from "#/lib/api";
import { api } from "#/lib/api";
import { noteKeys } from "#/lib/query-keys";

export function useNotes() {
	return useQuery({
		queryKey: noteKeys.all,
		queryFn: async () => {
			const { data } = await api<{ notes: Note[] }>("/notes");
			return data.notes;
		},
	});
}

export function useCreateNote() {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: async (values: { title: string; body: string }) => {
			const { data } = await api<Note>("/notes", {
				method: "POST",
				headers: { "Content-Type": "application/json" },
				body: JSON.stringify(values),
			});
			return data;
		},
		onSuccess: () => queryClient.invalidateQueries({ queryKey: noteKeys.all }),
	});
}

export function useUpdateNote() {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: async ({
			id,
			values,
		}: {
			id: string;
			values: { title: string; body: string };
		}) => {
			const { data } = await api<Note>(`/notes/${id}`, {
				method: "PATCH",
				headers: { "Content-Type": "application/json" },
				body: JSON.stringify(values),
			});
			return data;
		},
		onSuccess: () => queryClient.invalidateQueries({ queryKey: noteKeys.all }),
	});
}

export function useDeleteNote() {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: async (id: string) => {
			await api<void>(`/notes/${id}`, { method: "DELETE" });
		},
		onSuccess: () => queryClient.invalidateQueries({ queryKey: noteKeys.all }),
	});
}
