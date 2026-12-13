import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { ActivityEvent, Comment, TaskDetail } from "#/lib/api";
import { api } from "#/lib/api";
import { taskKeys } from "#/lib/query-keys";

export function useTaskDetail(ref: string) {
	return useQuery({
		queryKey: taskKeys.detail(ref),
		queryFn: async () => {
			const { data } = await api<TaskDetail>(`/tasks/${ref}`);
			return data;
		},
	});
}

export function useTaskComments(ref: string) {
	return useQuery({
		queryKey: taskKeys.comments(ref),
		queryFn: async () => {
			const { data } = await api<{ comments: Comment[] }>(
				`/tasks/${ref}/comments`,
			);
			return data.comments;
		},
	});
}

export function useTaskActivity(ref: string) {
	return useQuery({
		queryKey: taskKeys.activity(ref),
		queryFn: async () => {
			const { data } = await api<{ events: ActivityEvent[] }>(
				`/tasks/${ref}/activity`,
			);
			return data.events;
		},
	});
}

export function useAddComment(ref: string) {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: async (body: string) => {
			const { data } = await api<Comment>(`/tasks/${ref}/comments`, {
				method: "POST",
				headers: { "Content-Type": "application/json" },
				body: JSON.stringify({ body }),
			});
			return data;
		},
		onSuccess: () => {
			queryClient.invalidateQueries({ queryKey: taskKeys.comments(ref) });
			queryClient.invalidateQueries({ queryKey: taskKeys.activity(ref) });
		},
	});
}
