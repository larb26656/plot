import { useState } from "react";
import { Badge } from "#/components/ui/badge";
import { Button } from "#/components/ui/button";
import { Textarea } from "#/components/ui/textarea";
import type { ActivityEvent } from "#/lib/api";
import { MarkdownPreview } from "./MarkdownPreview";
import { formatRelative } from "./relative-time";

function WhoBadge({ kind }: { kind: string }) {
	return (
		<Badge
			variant={kind === "AGENT" ? "default" : "secondary"}
			className={kind === "AGENT" ? "" : "text-[10px]"}
		>
			{kind}
		</Badge>
	);
}

function AuditLine({ event }: { event: ActivityEvent }) {
	return (
		<li className="flex items-start gap-2 border-b py-2 text-sm last:border-b-0">
			<Badge variant="outline" className="text-[10px] text-muted-foreground">
				AUDIT
			</Badge>
			<div className="min-w-0 flex-1">
				<p className="text-sm">
					<span className="font-medium">{event.actor}</span>{" "}
					<span className="text-muted-foreground">{event.action}</span>
					{event.detail ? <span>: {event.detail}</span> : null}
				</p>
			</div>
			<span className="text-xs whitespace-nowrap text-muted-foreground">
				{formatRelative(event.created_at ?? "")} · via {event.via}
			</span>
		</li>
	);
}

function CommentLine({ event }: { event: ActivityEvent }) {
	return (
		<li className="flex items-start gap-2 border-b py-2 text-sm last:border-b-0">
			<WhoBadge kind={event.author ?? ""} />
			<div className="min-w-0 flex-1">
				<MarkdownPreview source={event.body ?? ""} />
			</div>
			<span className="text-xs whitespace-nowrap text-muted-foreground">
				{formatRelative(event.created_at ?? "")}
			</span>
		</li>
	);
}

/** ActivityFeed shows comments and audit events merged by time, newest first. */
export function ActivityFeed({
	events,
	onAddComment,
}: {
	events: ActivityEvent[];
	onAddComment: (body: string) => Promise<unknown>;
}) {
	const [draft, setDraft] = useState("");
	const newestFirst = [...events].reverse();

	const submit = () => {
		const body = draft.trim();
		if (!body) return;
		onAddComment(body)
			.then(() => setDraft(""))
			.catch(() => {
				// Keep the draft so the user can retry after the error toast.
			});
	};

	return (
		<section aria-label="Activity">
			<h3 className="mb-2 text-sm font-semibold">
				Activity — comments and audit log by time
			</h3>
			{events.length === 0 ? (
				<p className="rounded-md border bg-muted/40 p-3 text-sm text-muted-foreground">
					No activity yet.
				</p>
			) : (
				<ul className="rounded-md border bg-card px-3">
					{newestFirst.map((event) =>
						event.type === "comment" ? (
							<CommentLine key={event.id ?? ""} event={event} />
						) : (
							<AuditLine key={event.id ?? ""} event={event} />
						),
					)}
				</ul>
			)}
			<div className="mt-2 flex items-start gap-2">
				<Textarea
					aria-label="Add comment"
					placeholder="Add comment… (Markdown)"
					value={draft}
					rows={2}
					onChange={(event) => setDraft(event.target.value)}
				/>
				<Button disabled={draft.trim() === ""} onClick={() => void submit()}>
					Comment
				</Button>
			</div>
			<p className="mt-1 text-xs text-muted-foreground">
				Author is derived from the credential: JWT = HUMAN, API key = AGENT.
				Comments are immutable; the audit log is not readable over MCP.
			</p>
		</section>
	);
}
