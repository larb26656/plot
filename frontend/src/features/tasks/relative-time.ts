// Relative-time formatting for the activity feed.

/** Render a timestamp as a short relative label, newest-aware. */
export function formatRelative(iso: string, now: Date = new Date()): string {
	const then = new Date(iso);
	const seconds = Math.max(0, (now.getTime() - then.getTime()) / 1000);
	if (seconds < 60) return "just now";
	const minutes = Math.floor(seconds / 60);
	if (minutes < 60) return `${minutes}m ago`;
	const hours = Math.floor(minutes / 60);
	if (hours < 24) return `${hours}h ago`;
	const days = Math.floor(hours / 24);
	if (days < 7) return `${days}d ago`;
	return new Intl.DateTimeFormat(undefined, { dateStyle: "medium" }).format(
		then,
	);
}
