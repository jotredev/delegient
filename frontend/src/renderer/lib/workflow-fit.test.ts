import { describe, expect, it } from "vitest";
import { computeFitViewport } from "./workflow-fit";

const limits = { minZoom: 0.8, maxZoom: 1 };

describe("computeFitViewport", () => {
	it("centres a map that fits both ways, at zoom 1", () => {
		const v = computeFitViewport({ width: 600, height: 400 }, { width: 1000, height: 800 }, limits);
		expect(v).toEqual({ x: 200, y: 200, zoom: 1 });
	});

	it("shrinks to fit when it can, and centres", () => {
		const v = computeFitViewport({ width: 1250, height: 500 }, { width: 1000, height: 800 }, limits);
		expect(v.zoom).toBeCloseTo(0.8);
		expect(v.x).toBeCloseTo(0);
		expect(v.y).toBeCloseTo((800 - 500 * 0.8) / 2);
	});

	it("never goes below the readable minimum and anchors to the top when the map is taller than the viewport", () => {
		const v = computeFitViewport({ width: 500, height: 2000 }, { width: 400, height: 700 }, limits);
		expect(v.zoom).toBe(0.8);
		expect(v.y).toBe(0);
	});

	it("anchors to the left when the map is wider than the viewport at the minimum zoom", () => {
		const v = computeFitViewport({ width: 3000, height: 300 }, { width: 800, height: 600 }, limits);
		expect(v.zoom).toBe(0.8);
		expect(v.x).toBe(0);
		expect(v.y).toBeCloseTo((600 - 300 * 0.8) / 2);
	});

	it("applies the same rule to the vertical minimum", () => {
		const v = computeFitViewport({ width: 300, height: 2000 }, { width: 360, height: 640 }, { minZoom: 0.6, maxZoom: 1 });
		expect(v.zoom).toBe(0.6);
		expect(v.y).toBe(0);
		expect(v.x).toBeCloseTo((360 - 300 * 0.6) / 2);
	});

	it("keeps the padding on the anchored edge", () => {
		const v = computeFitViewport({ width: 500, height: 2000 }, { width: 400, height: 700 }, { ...limits, padding: 12 });
		expect(v.y).toBe(12);
	});
});
