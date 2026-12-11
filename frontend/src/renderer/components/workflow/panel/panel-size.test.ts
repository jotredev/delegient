import { describe, expect, it } from "vitest";
import { panelSize } from "./panel-size";

describe("panelSize", () => {
	it("is min(640, 55 %) beside the map, the same for every tab", () => {
		expect(panelSize({ pane: { width: 1600, height: 800 }, beside: true })).toEqual({ width: 640 });
		expect(panelSize({ pane: { width: 1000, height: 800 }, beside: true })).toEqual({ width: 550 });
	});

	it("falls back to the fixed width before the pane is measured", () => {
		expect(panelSize({ pane: { width: 0, height: 0 }, beside: true })).toEqual({ width: 640 });
	});

	it("takes 60 % of the height below the map, never less than 280 px", () => {
		expect(panelSize({ pane: { width: 700, height: 900 }, beside: false })).toEqual({ height: 540 });
		expect(panelSize({ pane: { width: 700, height: 300 }, beside: false })).toEqual({ height: 280 });
	});
});
