import { describe, expect, it } from "vitest";

import { getRevealWidths } from "./get-reveal-widths";

describe("getRevealWidths", () => {
	it("gives the active item the free width and collapses the rest", () => {
		expect(getRevealWidths(232, 3, 2)).toEqual([40, 40, 144]);
	});

	it("works when the active item is the first one", () => {
		expect(getRevealWidths(160, 2, 0)).toEqual([112, 40]);
	});

	it("throws a RangeError when the active index is out of range", () => {
		expect(() => getRevealWidths(232, 3, 3)).toThrow(RangeError);
		expect(() => getRevealWidths(232, 3, -1)).toThrow(RangeError);
	});

	it("never gives the active item less than the collapsed width", () => {
		expect(getRevealWidths(60, 3, 1)).toEqual([40, 40, 40]);
	});

	it("accepts custom padding and collapsed width", () => {
		expect(getRevealWidths(100, 2, 1, { padding: 10, collapsedWidth: 30 })).toEqual([30, 50]);
	});
});
