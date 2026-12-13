import { Link } from "@tanstack/react-router";
import { useState } from "react";
import { ErrorState } from "#/components/ErrorState";
import { AppBar } from "#/components/layout/AppBar";
import { AppMenuButton } from "#/components/layout/AppMenuButton";
import { Button } from "#/components/ui/button";
import { Input } from "#/components/ui/input";
import { Skeleton } from "#/components/ui/skeleton";
import { Textarea } from "#/components/ui/textarea";
import { ReadyBadge, StatusBadge, TargetBadge } from "#/features/board/badges";
import { TaskDialog } from "#/features/board/TaskDialog";
import {
	useAddComment,
	useCreateTask,
	usePatchTask,
	useTaskActivity,
	useTaskDetail,
	useTasks,
} from "#/hooks/queries";
import type { PatchTaskInput } from "#/lib/api";
import { ActivityFeed } from "./ActivityFeed";
import { MarkdownPreview } from "./MarkdownPreview";
import { MetaPanel } from "./MetaPanel";
import { toggleChecklistItem } from "./markdown";

/**
 * TaskDetailView is the human task detail page: edit every field, toggle the
 * Markdown description between editor and tickable GFM preview, follow the
 * ancestor chain and children, and watch the merged activity feed.
 */
export function TaskDetailView({ taskRef }: { taskRef: string }) {
	const detail = useTaskDetail(taskRef);
	const activity = useTaskActivity(taskRef);
	const patchTask = usePatchTask();
	const addComment = useAddComment(taskRef);
	const createTask = useCreateTask();

	const task = detail.data?.task;
	const projectTasks = useTasks(
		{ project: task?.project ?? "" },
		{
			enabled: Boolean(task),
		},
	);
	const syncKey = task ? `${task.id}:${task.updated_at}` : "";
	const [syncedKey, setSyncedKey] = useState("");
	const [title, setTitle] = useState("");
	const [description, setDescription] = useState("");
	const [dirty, setDirty] = useState(false);
	const [preview, setPreview] = useState(false);
	const [childOpen, setChildOpen] = useState(false);

	if (task && syncKey !== syncedKey) {
		// Sync the draft with the freshly loaded (or revalidated) task.
		setSyncedKey(syncKey);
		setTitle(task.title ?? "");
		setDescription(task.description ?? "");
		setDirty(false);
	}

	const patch = (values: PatchTaskInput) =>
		patchTask.mutateAsync({ ref: taskRef, values });

	const toggleItem = (index: number, checked: boolean) => {
		const updated = toggleChecklistItem(description, index, checked);
		if (updated === null) return;
		setDescription(updated);
		// Ticking writes `[x]` straight back into the markdown the agent edits.
		void patch({ description: updated });
	};

	const saveDraft = () => {
		if (!task) return;
		const values: PatchTaskInput = {};
		if (title !== task.title) values.title = title;
		if (description !== task.description) values.description = description;
		if (Object.keys(values).length === 0) return;
		patch(values)
			.then(() => setDirty(false))
			.catch(() => {
				// Keep the draft so the user can retry after the error toast.
			});
	};

	if (detail.isError) {
		return (
			<>
				<AppBar title={taskRef} left={<AppMenuButton />} />
				<section className="mx-auto max-w-5xl p-4 md:py-7">
					<ErrorState
						error={detail.error}
						title="Could not load task"
						message="We could not reach the server for this task"
						action={
							<Button variant="outline" onClick={() => void detail.refetch()}>
								Try again
							</Button>
						}
					/>
				</section>
			</>
		);
	}

	if (!task) {
		return (
			<>
				<AppBar title={taskRef} left={<AppMenuButton />} />
				<section className="mx-auto max-w-5xl space-y-3 p-4 md:py-7">
					<Skeleton className="h-5 w-40" />
					<Skeleton className="h-9 w-3/4" />
					<Skeleton className="h-48 w-full" />
				</section>
			</>
		);
	}

	const projectCode = (task.identifier ?? "").split("-")[0] ?? "";
	const parentOptions = [
		...(detail.data?.ancestors ?? []),
		...(detail.data?.children ?? []),
	]
		.concat([
			{
				identifier: task.identifier ?? "",
				title: task.title ?? "",
				description: "",
				status: "",
				target: "",
				ready_for_agent: false,
			},
		])
		.map((summary) => ({
			identifier: summary.identifier ?? "",
			title: summary.title ?? "",
		}));

	return (
		<>
			<AppBar title={task.identifier ?? ""} left={<AppMenuButton />} />
			<section className="mx-auto max-w-5xl space-y-4 p-4 sm:px-6 md:py-7">
				<nav
					aria-label="Ancestor chain"
					className="text-sm text-muted-foreground"
				>
					{(detail.data?.ancestors ?? []).map((ancestor) => (
						<span key={ancestor.identifier}>
							<Link
								to="/tasks/$ref"
								params={{ ref: ancestor.identifier ?? "" }}
								className="hover:underline"
							>
								{ancestor.identifier} {ancestor.title}
							</Link>
							{" ← "}
						</span>
					))}
					<span className="font-semibold text-foreground">
						{task.identifier}
					</span>
				</nav>

				<div className="grid items-start gap-5 lg:grid-cols-[1fr_280px]">
					<div className="space-y-4 rounded-xl border bg-card p-5">
						<div className="flex flex-wrap items-center justify-between gap-2">
							<span className="font-mono text-xs text-muted-foreground">
								{task.identifier}
								{task.parent ? ` · child of ${task.parent}` : " · top-level"}
							</span>
							<span className="flex gap-1">
								<StatusBadge status={task.status ?? ""} />
								<TargetBadge target={task.target ?? ""} />
								<ReadyBadge ready={task.ready_for_agent ?? false} />
							</span>
						</div>

						<h2 className="text-lg font-semibold">{task.title}</h2>

						<div className="space-y-4">
							<label
								htmlFor="task-detail-title"
								className="block text-xs font-semibold text-muted-foreground"
							>
								Title
							</label>
							<Input
								id="task-detail-title"
								value={title}
								onChange={(event) => {
									setTitle(event.target.value);
									setDirty(true);
								}}
							/>

							<div>
								<div className="mb-1 flex items-center justify-between">
									<label
										htmlFor="task-detail-description"
										className="text-xs font-semibold text-muted-foreground"
									>
										Description (Markdown)
									</label>
									<Button
										variant="ghost"
										size="sm"
										onClick={() => setPreview((current) => !current)}
									>
										{preview ? "Edit" : "Preview"}
									</Button>
								</div>
								{preview ? (
									<MarkdownPreview
										source={description}
										onToggleItem={toggleItem}
									/>
								) : (
									<Textarea
										id="task-detail-description"
										spellCheck={false}
										className="font-mono text-xs"
										rows={10}
										value={description}
										onChange={(event) => {
											setDescription(event.target.value);
											setDirty(true);
										}}
									/>
								)}
								<p className="mt-1 text-xs text-muted-foreground">
									✱ Ticking a checkbox writes `[x]` back into the same markdown
									the agent edits over MCP.
								</p>
							</div>

							<div className="flex flex-wrap gap-2 border-t pt-3">
								<Button
									onClick={() => void saveDraft()}
									disabled={
										!dirty ||
										(title === task.title && description === task.description)
									}
								>
									Save
								</Button>
								<Button
									variant="secondary"
									onClick={() => void patch({ status: "DONE" })}
									title="Human-only: agents can only request review"
								>
									✓ Done — close task
								</Button>
								<Button
									variant="outline"
									onClick={() => void patch({ status: "WONTFIX" })}
									title="Human-only terminal status"
								>
									Wontfix
								</Button>
							</div>
						</div>

						<ActivityFeed
							events={activity.data ?? []}
							onAddComment={(body) => addComment.mutateAsync(body)}
						/>
					</div>

					<MetaPanel
						task={task}
						ancestors={detail.data?.ancestors ?? []}
						childTasks={detail.data?.children ?? []}
						projectTasks={projectTasks.data}
						onPatch={patch}
						onOpenChild={() => setChildOpen(true)}
					/>
				</div>
			</section>
			<TaskDialog
				open={childOpen}
				onOpenChange={setChildOpen}
				projectCode={projectCode}
				parentOptions={parentOptions}
				defaultParent={task.identifier ?? ""}
				onSubmit={(values) =>
					createTask
						.mutateAsync({
							project: projectCode,
							values: {
								title: values.title,
								description: values.description,
								target: values.target,
								parent:
									values.parent === "none"
										? undefined
										: values.parent || undefined,
							},
						})
						.then(() => setChildOpen(false))
						.catch(() => {
							// Keep the dialog open so the user can retry.
						})
				}
			/>
		</>
	);
}
