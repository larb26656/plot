import { Badge } from "#/components/ui/badge";
import { STATUS_OPTIONS } from "./TaskDialog";

const statusBadgeClass: Record<string, string> = {
	BACKLOG: "bg-muted text-muted-foreground",
	TODO: "bg-blue-500/15 text-blue-700 dark:text-blue-300",
	IN_PROGRESS: "bg-amber-500/15 text-amber-700 dark:text-amber-300",
	NEEDS_REVIEW: "bg-violet-500/15 text-violet-700 dark:text-violet-300",
	DONE: "bg-emerald-500/15 text-emerald-700 dark:text-emerald-300",
	NEEDS_INFO: "bg-sky-500/15 text-sky-700 dark:text-sky-300",
	WONTFIX: "bg-zinc-500/15 text-zinc-600 dark:text-zinc-300",
};

export function StatusBadge({ status }: { status: string }) {
	return (
		<Badge
			variant="secondary"
			className={statusBadgeClass[status] ?? "bg-muted text-muted-foreground"}
		>
			{status}
		</Badge>
	);
}

export function TargetBadge({ target }: { target: string }) {
	return (
		<Badge variant={target === "AGENT" ? "default" : "outline"}>{target}</Badge>
	);
}

export function ReadyBadge({ ready }: { ready: boolean }) {
	if (!ready) {
		return <span className="text-xs text-muted-foreground">—</span>;
	}
	return <Badge variant="secondary">ready</Badge>;
}

export { STATUS_OPTIONS };
