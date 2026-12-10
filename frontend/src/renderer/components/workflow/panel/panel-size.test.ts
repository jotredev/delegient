import { describe, expect, it } from "vitest";
import { panelSize } from "./panel-size";

describe("panelSize", () => {
	it("is min(480, 45 %) beside the map and min(760, 65 %) when wide", () => {
		expect(panelSize({ pane: { width: 1600, height: 800 }, beside: true, wide: false })).toEqual({ width: 480 });
		expect(panelSize({ pane: { width: 1000, height: 800 }, beside: true, wide: false })).toEqual({ width: 450 });
		expect(panelSize({ pane: { width: 1600, height: 800 }, beside: true, wide: true })).toEqual({ width: 760 });
		expect(panelSize({ pane: { width: 1000, height: 800 }, beside: true, wide: true })).toEqual({ width: 650 });
	});

	it("falls back to the fixed widths before the pane is measured", () => {
		expect(panelSize({ pane: { width: 0, height: 0 }, beside: true, wide: false })).toEqual({ width: 480 });
		expect(panelSize({ pane: { width: 0, height: 0 }, beside: true, wide: true })).toEqual({ width: 760 });
	});

	it("takes 60 % of the height below the map, never less than 280 px", () => {
		expect(panelSize({ pane: { width: 700, height: 900 }, beside: false, wide: false })).toEqual({ height: 540 });
		expect(panelSize({ pane: { width: 700, height: 300 }, beside: false, wide: true })).toEqual({ height: 280 });
	});
});
