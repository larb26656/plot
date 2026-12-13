import { ApiError, authHeaders, baseURL } from "./client";

/**
 * BoardEvent is one board mutation from the SSE stream (backend
 * `GET /api/v1/events`). Kinds reuse the audit action names plus
 * `project_created`.
 */
export type BoardEvent = {
	project_id: string;
	project_code: string;
	task_id?: string;
	task_identifier?: string;
	kind: string;
	actor: string;
	via: string;
	at: string;
};

/**
 * createSSEParser incrementally splits a text stream into SSE `data:`
 * payloads. Feed it chunks as they arrive; it returns every complete
 * frame's payload, keeping incomplete bytes buffered for the next chunk.
 * Comment lines (`: ping` keepalives) and other fields are ignored.
 */
export function createSSEParser() {
	let buffer = "";
	return {
		push(chunk: string): string[] {
			buffer += chunk;
			const frames = buffer.split("\n\n");
			buffer = frames.pop() ?? "";
			return frames
				.map(parseFrame)
				.filter((payload): payload is string => payload !== null);
		},
	};
}

function parseFrame(frame: string): string | null {
	const data = frame
		.split("\n")
		.flatMap((line) =>
			line.startsWith("data:") ? [line.slice(5).replace(/^ /, "")] : [],
		)
		.join("\n");
	return data === "" ? null : data;
}

/**
 * streamBoardEvents connects to `GET /api/v1/events` with the normal
 * Authorization header (EventSource cannot set headers, so this is a fetch
 * stream) and forwards every board event to onEvent. It resolves when the
 * stream ends; callers reconnect on their own backoff.
 */
export async function streamBoardEvents(
	onEvent: (event: BoardEvent) => void,
	signal: AbortSignal,
): Promise<void> {
	const response = await fetch(`${baseURL()}/events`, {
		headers: authHeaders(),
		signal,
	});
	if (!response.ok) {
		throw new ApiError(
			"UNKNOWN",
			`Event stream failed (${response.status})`,
			response.status,
		);
	}
	if (!response.body) {
		throw new ApiError("UNKNOWN", "Event stream has no body", response.status);
	}

	const reader = response.body.getReader();
	const parser = createSSEParser();
	const decoder = new TextDecoder();
	for (;;) {
		const { done, value } = await reader.read();
		if (done) {
			return;
		}
		for (const payload of parser.push(
			decoder.decode(value, { stream: true }),
		)) {
			onEvent(JSON.parse(payload) as BoardEvent);
		}
	}
}
