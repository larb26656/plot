import { Link } from "@tanstack/react-router";
import { Plus, X } from "lucide-react";
import { Badge } from "#/components/ui/badge";
import { Button } from "#/components/ui/button";
import {
	Select,
	SelectContent,
	SelectItem,
	SelectTrigger,
	SelectValue,
} from "#/components/ui/select";
import {
	ReadyBadge,
	STATUS_OPTIONS,
	StatusBadge,
} from "#/features/board/badges";
import type { PatchTaskInput, Task, TaskSummary } from "#/lib/api";

const OPEN_STATUSES = STATUS_OPTIONS.filter(
	(status) => status !== "DONE" && status !== "WONTFIX",
);

function MetaLabel({ children }: { children: string }) {
	return (
		<dt className="mt-3 text-[11px] font-semibold tracking-wide text-muted-foreground uppercase first:mt-0">
			{children}
		</dt>
	);
}

/**
 * MetaPanel is the right-hand column of the task detail page: editable
 * status/target, the blocker set, the human-only Ready button, the ancestor
 * chain, and child tasks.
 */
export function MetaPanel({
	task,
	ancestors,
	childTasks,
	projectTasks,
	onPatch,
	onOpenChild,
}: {
	task: Task;
	ancestors: TaskSummary[];
	childTasks: TaskSummary[];
	projectTasks: Task[] | undefined;
	onPatch: (values: PatchTaskInput) => Promise<unknown>;
	onOpenChild: () => void;
}) {
	const blockers = task.blocked_by ?? [];
	const blockerIdentifiers = blockers.map(
		(blocker) => blocker.identifier ?? "",
	);

	const removeBlocker = (identifier: string) =>
		void onPatch({
			blocked_by: blockerIdentifiers.filter((id) => id !== identifier),
		});

	const addBlocker = (identifier: string) => {
		if (!identifier || blockerIdentifiers.includes(identifier)) return;
		void onPatch({ blocked_by: [...blockerIdentifiers, identifier] });
	};

	const candidates = (projectTasks ?? []).filter(
		(candidate) =>
			candidate.identifier !== task.identifier &&
			!blockerIdentifiers.includes(candidate.identifier ?? ""),
	);

	return (
		<div className="space-y-4">
			<div className="rounded-xl border bg-card p-4">
				<dl>
					<MetaLabel>Status</MetaLabel>
					<dd>
						<Select
							value={task.status ?? ""}
							onValueChange={(status) => {
								if (status) void onPatch({ status });
							}}
						>
							<SelectTrigger aria-label="Status">
								<SelectValue />
							</SelectTrigger>
							<SelectContent>
								{OPEN_STATUSES.map((status) => (
									<SelectItem key={status} value={status}>
										{status}
									</SelectItem>
								))}
								<SelectItem value="DONE" disabled>
									DONE — human-only
								</SelectItem>
								<SelectItem value="WONTFIX" disabled>
									WONTFIX — human-only
								</SelectItem>
							</SelectContent>
						</Select>
					</dd>

					<MetaLabel>Execution target</MetaLabel>
					<dd>
						<Select
							value={task.target ?? ""}
							onValueChange={(target) => {
								if (target) void onPatch({ target });
							}}
						>
							<SelectTrigger aria-label="Execution target">
								<SelectValue />
							</SelectTrigger>
							<SelectContent>
								<SelectItem value="HUMAN">HUMAN</SelectItem>
								<SelectItem value="AGENT">AGENT</SelectItem>
							</SelectContent>
						</Select>
					</dd>

					<MetaLabel>Blocked by</MetaLabel>
					<dd className="flex flex-wrap items-center gap-1">
						{blockers.length === 0 ? (
							<span className="text-sm text-muted-foreground">— none</span>
						) : (
							blockers.map((blocker) => (
								<Badge key={blocker.identifier} variant="outline">
									{blocker.identifier}
									{blocker.status === "DONE" || blocker.status === "WONTFIX"
										? " ✓"
										: " ●"}
									<button
										type="button"
										aria-label={`Remove blocker ${blocker.identifier}`}
										onClick={() => removeBlocker(blocker.identifier ?? "")}
									>
										<X className="size-3" />
									</button>
								</Badge>
							))
						)}
						{candidates.length > 0 ? (
							<Select
								value=""
								onValueChange={(value) => {
									if (value) addBlocker(value);
								}}
							>
								<SelectTrigger
									aria-label="Add blocker"
									className="w-10 border-dashed"
								>
									<Plus className="size-3" />
								</SelectTrigger>
								<SelectContent>
									{candidates.map((candidate) => (
										<SelectItem
											key={candidate.identifier}
											value={candidate.identifier ?? ""}
										>
											{candidate.identifier} — {candidate.title}
										</SelectItem>
									))}
								</SelectContent>
							</Select>
						) : null}
					</dd>

					{task.target === "AGENT" ? (
						<>
							<MetaLabel>Ready for agent</MetaLabel>
							<dd>
								<Button
									className="w-full"
									variant={task.ready_for_agent ? "outline" : "default"}
									onClick={() =>
										void onPatch({ ready_for_agent: !task.ready_for_agent })
									}
								>
									{task.ready_for_agent ? "Revoke ready" : "✓ Ready for agent"}
								</Button>
							</dd>
						</>
					) : (
						<ReadyBadge ready={task.ready_for_agent ?? false} />
					)}
				</dl>
			</div>

			<div className="rounded-xl border bg-card p-4">
				<MetaLabel>Ancestors (root → leaf)</MetaLabel>
				<ul className="mt-1 space-y-2 text-sm">
					{ancestors.map((ancestor) => (
						<li key={ancestor.identifier}>
							<Link
								to="/tasks/$ref"
								params={{ ref: ancestor.identifier ?? "" }}
								className="font-mono text-xs text-muted-foreground"
							>
								{ancestor.identifier}
							</Link>{" "}
							<Link
								to="/tasks/$ref"
								params={{ ref: ancestor.identifier ?? "" }}
								className="font-medium hover:underline"
							>
								{ancestor.title}
							</Link>
							{ancestor.description ? (
								<p className="line-clamp-2 text-xs text-muted-foreground">
									{ancestor.description}
								</p>
							) : null}
						</li>
					))}
					<li className="border-t pt-2">
						<span className="font-mono text-xs text-muted-foreground">
							{task.identifier}
						</span>{" "}
						<span className="font-semibold">{task.title}</span>
					</li>
				</ul>

				<MetaLabel>Child tasks</MetaLabel>
				<ul className="mt-1 divide-y text-sm">
					{childTasks.map((child) => (
						<li key={child.identifier} className="flex items-center gap-2 py-2">
							<Link
								to="/tasks/$ref"
								params={{ ref: child.identifier ?? "" }}
								className="min-w-0 flex-1 hover:underline"
							>
								<span className="font-mono text-xs text-muted-foreground">
									{child.identifier}
								</span>{" "}
								<span className="font-medium">{child.title}</span>
							</Link>
							<StatusBadge status={child.status ?? ""} />
						</li>
					))}
					{childTasks.length === 0 ? (
						<li className="py-2 text-sm text-muted-foreground">No children</li>
					) : null}
				</ul>
				<Button variant="outline" className="mt-2 w-full" onClick={onOpenChild}>
					<Plus data-icon="inline-start" />
					Child task
				</Button>
			</div>
		</div>
	);
}
