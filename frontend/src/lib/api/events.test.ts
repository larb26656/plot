import { describe, expect, test } from "vitest";
import { createSSEParser } from "./events";

describe("createSSEParser", () => {
	test("extracts data payloads from complete frames", () => {
		const parser = createSSEParser();
		expect(parser.push('data: {"kind":"task_created"}\n\n')).toEqual([
			'{"kind":"task_created"}',
		]);
	});

	test("buffers chunks split mid-frame", () => {
		const parser = createSSEParser();
		expect(parser.push('data: {"kind":"sta')).toEqual([]);
		expect(parser.push('tus_change"}\n\ndata: {"kind":"c')).toEqual([
			'{"kind":"status_change"}',
		]);
		expect(parser.push('omment"}\n\n')).toEqual(['{"kind":"comment"}']);
	});

	test("ignores keepalive comments and other fields", () => {
		const parser = createSSEParser();
		expect(
			parser.push(': ping\n\nid: 1\ndata: {"kind":"x"}\nretry: 3000\n\n'),
		).toEqual(['{"kind":"x"}']);
	});

	test("joins multi-line data payloads", () => {
		const parser = createSSEParser();
		expect(parser.push("data: a\ndata: b\n\n")).toEqual(["a\nb"]);
	});

	test("data without a space still parses", () => {
		const parser = createSSEParser();
		expect(parser.push('data:{"kind":"y"}\n\n')).toEqual(['{"kind":"y"}']);
	});
});
