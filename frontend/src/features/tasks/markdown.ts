// Checklist write-back helpers for the Markdown description field.

// CHECK_ITEM matches one task-list line: `- [x]`, `* [ ]`, `1. [x]`, …
const CHECK_ITEM = /^(\s*(?:[-*+]|\d+[.)])\s+\[)( |x)(\].*)$/;

export type ChecklistItem = {
	index: number;
	checked: boolean;
	line: number;
};

/** List the task-list checkboxes in a Markdown source, in document order. */
export function checklistItems(markdown: string): ChecklistItem[] {
	const items: ChecklistItem[] = [];
	let index = 0;
	for (const [line, text] of markdown.split("\n").entries()) {
		const match = CHECK_ITEM.exec(text);
		if (!match) {
			continue;
		}
		items.push({ index, checked: match[2] === "x", line });
		index += 1;
	}
	return items;
}

/**
 * toggleChecklistItem flips the checkbox at the given document-order index
 * and returns the updated Markdown source, or null when the source has no
 * such checkbox. The written-back marker is the same `[x]` the agent edits
 * through MCP.
 */
export function toggleChecklistItem(
	markdown: string,
	index: number,
	checked: boolean,
): string | null {
	const item = checklistItems(markdown).find((entry) => entry.index === index);
	if (!item) {
		return null;
	}
	const lines = markdown.split("\n");
	lines[item.line] = lines[item.line].replace(
		CHECK_ITEM,
		(_match, prefix: string, _state: string, suffix: string) =>
			`${prefix}${checked ? "x" : " "}${suffix}`,
	);
	return lines.join("\n");
}
