import { describe, expect, it } from "vitest";

import { getIndicatorRect } from "./get-indicator-rect";

describe("getIndicatorRect", () => {
	it("maps the item offsets to the indicator position and width", () => {
		expect(getIndicatorRect({ offsetLeft: 84, offsetWidth: 144 })).toEqual({ x: 84, width: 144 });
	});

	it("adds the vertical position and the height with both axes", () => {
		expect(getIndicatorRect({ offsetLeft: 4, offsetWidth: 100, offsetTop: 90, offsetHeight: 80 }, "both")).toEqual({ x: 4, y: 90, width: 100, height: 80 });
	});

	it("falls back to zero when the item has no vertical measures", () => {
		expect(getIndicatorRect({ offsetLeft: 4, offsetWidth: 100 }, "both")).toEqual({
			x: 4,
			y: 0,
			width: 100,
			height: 0,
		});
	});
});
