import { useRef } from "react";
import type { Task } from "#/lib/api";
import { ReadyBadge, StatusBadge, TargetBadge } from "./badges";
import { STATUS_OPTIONS } from "./TaskDialog";

type TaskRef = {
	id?: string;
	identifier?: string;
};

export function KanbanView({
	tasks,
	onMoveStatus,
}: {
	tasks: Task[];
	onMoveStatus: (ref: string, status: string) => void;
}) {
	const dragging = useRef<TaskRef | null>(null);

	const startDrag = (task: TaskRef) => (event: React.DragEvent) => {
		dragging.current = task;
		event.dataTransfer.setData("text/plain", task.identifier ?? "");
		event.dataTransfer.effectAllowed = "move";
	};

	const dropOn = (status: string) => (event: React.DragEvent) => {
		event.preventDefault();
		const task = dragging.current;
		dragging.current = null;
		if (task) {
			onMoveStatus(task.identifier || task.id || "", status);
		}
	};

	return (
		<div
			className="flex items-start gap-3 overflow-x-auto pb-2"
			data-testid="kanban-board"
		>
			{STATUS_OPTIONS.map((status) => {
				const column = tasks.filter((task) => task.status === status);
				return (
					// biome-ignore lint/a11y/noStaticElementInteractions: HTML5 drag-and-drop column target
					<div
						key={status}
						data-status={status}
						className="min-w-56 flex-1 rounded-lg bg-muted/50 p-2"
						onDragOver={(event) => event.preventDefault()}
						onDrop={dropOn(status)}
					>
						<h3
							aria-label={status}
							className="mb-2 flex items-center justify-between px-1 text-xs font-semibold text-muted-foreground"
						>
							<StatusBadge status={status} />
							<span>{column.length}</span>
						</h3>
						<div className="space-y-2">
							{column.map((task) => (
								<KanbanCard
									key={task.id}
									task={task}
									onDragStart={startDrag({
										id: task.id,
										identifier: task.identifier ?? "",
									})}
								/>
							))}
						</div>
					</div>
				);
			})}
		</div>
	);
}

function KanbanCard({
	task,
	onDragStart,
}: {
	task: Task;
	onDragStart: (event: React.DragEvent) => void;
}) {
	return (
		// biome-ignore lint/a11y/noStaticElementInteractions: HTML5 drag-and-drop card source
		<div
			draggable
			onDragStart={onDragStart}
			className="rounded-md border bg-card p-2.5"
		>
			<span className="block font-mono text-xs text-muted-foreground">
				{task.identifier}
			</span>
			<div className="my-1 text-[13px] font-medium">{task.title}</div>
			<div className="flex flex-wrap items-center gap-1">
				<TargetBadge target={task.target ?? ""} />
				<ReadyBadge ready={task.ready_for_agent ?? false} />
			</div>
			{(task.blocked_by ?? []).length > 0 ? (
				<div className="mt-1.5 flex flex-wrap gap-1">
					{task.blocked_by?.map((blocker) => (
						<span
							key={blocker.identifier}
							className="rounded border bg-background px-1.5 py-px font-mono text-[11px] text-muted-foreground"
						>
							{blocker.identifier}
							{blocker.status === "DONE" || blocker.status === "WONTFIX"
								? " ✓"
								: " ●"}
						</span>
					))}
				</div>
			) : null}
		</div>
	);
}
