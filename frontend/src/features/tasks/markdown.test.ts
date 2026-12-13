import { describe, expect, it } from "vitest";
import { checklistItems, toggleChecklistItem } from "./markdown";

const source = [
	"## Work",
	"",
	"- [x] done item",
	"- [ ] open item",
	"  * [ ] nested open",
	"",
	"not a checkbox: [ ] plain brackets",
	"1. [x] ordered done",
].join("\n");

describe("checklistItems", () => {
	it("lists task-list checkboxes in document order", () => {
		expect(checklistItems(source)).toEqual([
			{ index: 0, checked: true, line: 2 },
			{ index: 1, checked: false, line: 3 },
			{ index: 2, checked: false, line: 4 },
			{ index: 3, checked: true, line: 7 },
		]);
	});

	it("ignores inline bracket text outside list items", () => {
		expect(checklistItems("see [ ] and [x] in prose")).toEqual([]);
	});
});

describe("toggleChecklistItem", () => {
	it("writes [x] back into the markdown at the ticked index", () => {
		const updated = toggleChecklistItem(source, 1, true);
		expect(updated).toContain("- [x] open item");
		expect(updated).toContain("- [x] done item");
	});

	it("clears the box when unticked", () => {
		const updated = toggleChecklistItem(source, 0, false);
		expect(updated).toContain("- [ ] done item");
	});

	it("handles nested and ordered markers", () => {
		const updated = toggleChecklistItem(source, 2, true);
		expect(updated).toContain("  * [x] nested open");
		expect(toggleChecklistItem(source, 3, false)).toContain(
			"1. [ ] ordered done",
		);
	});

	it("returns null for an unknown index", () => {
		expect(toggleChecklistItem(source, 9, true)).toBeNull();
	});

	it("round-trips through parse and toggle", () => {
		const updated = toggleChecklistItem(source, 1, true);
		expect(checklistItems(updated ?? "").map((item) => item.checked)).toEqual([
			true,
			true,
			false,
			true,
		]);
	});
});
