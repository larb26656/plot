import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { CreateTaskInput, PatchTaskInput, Project, Task } from "#/lib/api";
import { api } from "#/lib/api";
import { projectKeys, taskKeys } from "#/lib/query-keys";

export type TaskFilters = {
	project?: string;
	parent?: string;
	status?: string;
	target?: string;
	ready?: string;
	blocked?: string;
	q?: string;
};

export function useProjects() {
	return useQuery({
		queryKey: projectKeys.all,
		queryFn: async () => {
			const { data } = await api<{ projects: Project[] }>("/projects");
			return data.projects;
		},
	});
}

export function useCreateProject() {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: async (values: { code: string; name: string }) => {
			const { data } = await api<Project>("/projects", {
				method: "POST",
				headers: { "Content-Type": "application/json" },
				body: JSON.stringify(values),
			});
			return data;
		},
		onSuccess: () =>
			queryClient.invalidateQueries({ queryKey: projectKeys.all }),
	});
}

export function useTasks(
	filters: TaskFilters = {},
	options: { enabled?: boolean } = {},
) {
	return useQuery({
		queryKey: taskKeys.list(filters),
		queryFn: async () => {
			const params = new URLSearchParams();
			for (const [key, value] of Object.entries(filters)) {
				if (value) {
					params.set(key, value);
				}
			}
			const query = params.toString();
			const { data } = await api<{ tasks: Task[] }>(
				`/tasks${query ? `?${query}` : ""}`,
			);
			return data.tasks;
		},
		enabled: options.enabled,
	});
}

export function useCreateTask() {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: async ({
			project,
			values,
		}: {
			project: string;
			values: CreateTaskInput;
		}) => {
			const { data } = await api<Task>(`/projects/${project}/tasks`, {
				method: "POST",
				headers: { "Content-Type": "application/json" },
				body: JSON.stringify(values),
			});
			return data;
		},
		onSuccess: () => {
			queryClient.invalidateQueries({ queryKey: projectKeys.all });
			queryClient.invalidateQueries({ queryKey: taskKeys.all });
		},
	});
}

export function usePatchTask() {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: async ({
			ref,
			values,
		}: {
			ref: string;
			values: PatchTaskInput;
		}) => {
			const { data } = await api<Task>(`/tasks/${ref}`, {
				method: "PATCH",
				headers: { "Content-Type": "application/json" },
				body: JSON.stringify(values),
			});
			return data;
		},
		onSuccess: () => {
			queryClient.invalidateQueries({ queryKey: projectKeys.all });
			queryClient.invalidateQueries({ queryKey: taskKeys.all });
		},
	});
}
