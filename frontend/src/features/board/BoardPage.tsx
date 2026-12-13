import { Link } from "@tanstack/react-router";
import { Plus, RotateCcw } from "lucide-react";
import { useState } from "react";
import { EmptyState } from "#/components/EmptyState";
import { ErrorState } from "#/components/ErrorState";
import { AppBar } from "#/components/layout/AppBar";
import { AppMenuButton } from "#/components/layout/AppMenuButton";
import { Badge } from "#/components/ui/badge";
import { Button } from "#/components/ui/button";
import { Input } from "#/components/ui/input";
import {
	Select,
	SelectContent,
	SelectItem,
	SelectTrigger,
	SelectValue,
} from "#/components/ui/select";
import { useCreateTask, usePatchTask, useTasks } from "#/hooks/queries";
import type { Task, TaskBlocker } from "#/lib/api";
import { ReadyBadge, StatusBadge, TargetBadge } from "./badges";
import { KanbanView } from "./KanbanView";
import { STATUS_OPTIONS, TaskDialog, type TaskFormValues } from "./TaskDialog";

type Filters = {
	status: string;
	target: string;
	ready: string;
	blocked: string;
	q: string;
};

const EMPTY_FILTERS: Filters = {
	status: "",
	target: "",
	ready: "",
	blocked: "",
	q: "",
};

export function BoardPage({ code = "" }: { code?: string }) {
	const [filters, setFilters] = useState<Filters>(EMPTY_FILTERS);
	const [dialogOpen, setDialogOpen] = useState(false);
	const [view, setView] = useState<"list" | "kanban">("list");

	const tasksQuery = useTasks({ project: code, ...filters });
	const allTasksQuery = useTasks({ project: code });
	const createTask = useCreateTask();
	const patchTask = usePatchTask();

	const moveTask = (ref: string, status: string) => {
		patchTask.mutateAsync({ ref, values: { status } }).catch(() => {
			// Errors surface via the toast; keep the board as-is.
		});
	};

	const setFilter = (key: keyof Filters, value: string) => {
		setFilters((current) => ({ ...current, [key]: value }));
	};

	const submit = (values: TaskFormValues) => {
		createTask
			.mutateAsync({
				project: code,
				values: {
					title: values.title,
					description: values.description,
					target: values.target,
					parent:
						values.parent === "none" ? undefined : values.parent || undefined,
				},
			})
			.then(() => setDialogOpen(false))
			.catch(() => {
				// Keep the dialog open so the user can retry after the error toast.
			});
	};

	const parentOptions = (allTasksQuery.data ?? [])
		.map((task) => ({
			identifier: task.identifier ?? "",
			title: task.title ?? "",
		}))
		.filter((option) => option.identifier !== "");

	return (
		<>
			<AppBar title={code} left={<AppMenuButton />} />
			<section className="mx-auto max-w-4xl space-y-4 p-4 sm:px-6 md:py-7">
				<div className="flex items-center justify-between gap-2">
					<h1 className="text-lg font-semibold">Board — {code}</h1>
					<Button onClick={() => setDialogOpen(true)}>
						<Plus data-icon="inline-start" />
						New task
					</Button>
				</div>

				<FilterBar
					filters={filters}
					onFilter={setFilter}
					onClear={() => setFilters(EMPTY_FILTERS)}
					view={view}
					onView={setView}
				/>

				{tasksQuery.isError ? (
					<ErrorState
						error={tasksQuery.error}
						title="Could not load tasks"
						message="We could not reach the server for this board"
						action={
							<Button
								variant="outline"
								onClick={() => void tasksQuery.refetch()}
							>
								Try again
							</Button>
						}
					/>
				) : tasksQuery.data && tasksQuery.data.length === 0 ? (
					<EmptyState
						illustration="sleeping"
						title="No tasks match"
						description={
							Object.values(filters).some(Boolean)
								? "Try clearing the filters"
								: "Create the first task on this board"
						}
						action={
							<Button onClick={() => setDialogOpen(true)}>
								<Plus data-icon="inline-start" />
								New task
							</Button>
						}
					/>
				) : view === "kanban" ? (
					<KanbanView tasks={tasksQuery.data ?? []} onMoveStatus={moveTask} />
				) : (
					<TaskTable tasks={tasksQuery.data ?? []} />
				)}
			</section>
			<TaskDialog
				open={dialogOpen}
				onOpenChange={setDialogOpen}
				projectCode={code}
				parentOptions={parentOptions}
				onSubmit={submit}
			/>
		</>
	);
}

function FilterBar({
	filters,
	onFilter,
	onClear,
	view,
	onView,
}: {
	filters: Filters;
	onFilter: (key: keyof Filters, value: string) => void;
	onClear: () => void;
	view: "list" | "kanban";
	onView: (view: "list" | "kanban") => void;
}) {
	const dirty = Object.values(filters).some(Boolean);
	return (
		<form
			className="flex flex-wrap items-center gap-2"
			aria-label="Task filters"
			onSubmit={(event) => event.preventDefault()}
		>
			{/* biome-ignore lint/a11y/useSemanticElements: segmented view toggle */}
			<div
				role="group"
				aria-label="Board view"
				className="inline-flex overflow-hidden rounded-lg border"
			>
				<button
					type="button"
					aria-pressed={view === "list"}
					aria-label="List view"
					className={
						view === "list"
							? "bg-primary px-3 py-1.5 text-sm text-primary-foreground"
							: "bg-background px-3 py-1.5 text-sm text-muted-foreground"
					}
					onClick={() => onView("list")}
				>
					☰ List
				</button>
				<button
					type="button"
					aria-pressed={view === "kanban"}
					aria-label="Kanban view"
					className={
						view === "kanban"
							? "bg-primary px-3 py-1.5 text-sm text-primary-foreground"
							: "bg-background px-3 py-1.5 text-sm text-muted-foreground"
					}
					onClick={() => onView("kanban")}
				>
					▦ Kanban
				</button>
			</div>
			<FilterSelect
				label="Status"
				value={filters.status}
				onChange={(value) => onFilter("status", value)}
				options={STATUS_OPTIONS}
			/>
			<FilterSelect
				label="Target"
				value={filters.target}
				onChange={(value) => onFilter("target", value)}
				options={["HUMAN", "AGENT"]}
			/>
			<FilterSelect
				label="Ready"
				value={filters.ready}
				onChange={(value) => onFilter("ready", value)}
				options={["true", "false"]}
				display={["ready only", "not ready"]}
			/>
			<FilterSelect
				label="Blocked"
				value={filters.blocked}
				onChange={(value) => onFilter("blocked", value)}
				options={["true", "false"]}
				display={["blocked only", "unblocked"]}
			/>
			<Input
				type="search"
				placeholder="Search q… (identifier / title / description)"
				value={filters.q}
				onChange={(event) => onFilter("q", event.target.value)}
				aria-label="Search tasks"
				className="w-64"
			/>
			{dirty ? (
				<Button
					variant="ghost"
					size="sm"
					aria-label="Clear filters"
					onClick={onClear}
				>
					<RotateCcw />
					Clear
				</Button>
			) : null}
		</form>
	);
}

function FilterSelect({
	label,
	value,
	onChange,
	options,
	display,
}: {
	label: string;
	value: string;
	onChange: (value: string) => void;
	options: readonly string[];
	display?: string[];
}) {
	return (
		<Select
			value={value || "all"}
			onValueChange={(next) => onChange(next === "all" ? "" : String(next))}
		>
			<SelectTrigger aria-label={label}>
				<SelectValue>
					{value
						? `${label}: ${display?.[options.indexOf(value)] ?? value}`
						: `${label}: all`}
				</SelectValue>
			</SelectTrigger>
			<SelectContent>
				<SelectItem value="all">{label}: all</SelectItem>
				{options.map((option, index) => (
					<SelectItem key={option} value={option}>
						{label}: {display?.[index] ?? option}
					</SelectItem>
				))}
			</SelectContent>
		</Select>
	);
}

function TaskTable({ tasks }: { tasks: Task[] }) {
	return (
		<div className="overflow-x-auto rounded-xl border bg-card">
			<table className="w-full text-sm">
				<thead>
					<tr className="border-b text-left text-xs text-muted-foreground">
						<th className="px-3 py-2 font-medium">ID</th>
						<th className="px-3 py-2 font-medium">Task</th>
						<th className="px-3 py-2 font-medium">Status</th>
						<th className="px-3 py-2 font-medium">Target</th>
						<th className="px-3 py-2 font-medium">Ready</th>
						<th className="px-3 py-2 font-medium">Blocked by</th>
					</tr>
				</thead>
				<tbody>
					{tasks.map((task) => (
						<tr key={task.id} className="border-b last:border-b-0">
							<td className="px-3 py-2 font-mono text-xs whitespace-nowrap">
								<Link
									to="/tasks/$ref"
									params={{ ref: task.identifier ?? "" }}
									className="hover:underline"
								>
									{task.identifier}
								</Link>
							</td>
							<td className="px-3 py-2">
								<Link
									to="/tasks/$ref"
									params={{ ref: task.identifier ?? "" }}
									className="font-medium hover:underline"
								>
									{task.title}
								</Link>
								{task.parent ? (
									<span className="ml-2 text-xs text-muted-foreground">
										child of {task.parent}
									</span>
								) : (
									<span className="ml-2 text-xs text-muted-foreground">
										top-level
									</span>
								)}
							</td>
							<td className="px-3 py-2">
								<StatusBadge status={task.status ?? ""} />
							</td>
							<td className="px-3 py-2">
								<TargetBadge target={task.target ?? ""} />
							</td>
							<td className="px-3 py-2">
								<ReadyBadge ready={task.ready_for_agent ?? false} />
							</td>
							<td className="px-3 py-2">
								<Blockers blockers={task.blocked_by ?? []} />
							</td>
						</tr>
					))}
				</tbody>
			</table>
		</div>
	);
}

function Blockers({ blockers }: { blockers: TaskBlocker[] }) {
	if (blockers.length === 0) {
		return <span className="text-xs text-muted-foreground">—</span>;
	}
	return (
		<span className="flex flex-wrap gap-1">
			{blockers.map((blocker) => (
				<Badge key={blocker.identifier} variant="outline">
					{blocker.identifier}
					{blocker.status === "DONE" || blocker.status === "WONTFIX"
						? " ✓"
						: " ●"}
				</Badge>
			))}
		</span>
	);
}
