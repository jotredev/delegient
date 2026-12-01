import { describe, expect, it } from "vitest";
import { nextTooltipHovered } from "./next-tooltip-hovered";

describe("nextTooltipHovered", () => {
	it("keeps the hover while the tooltip can show", () => {
		expect(nextTooltipHovered(true, true)).toBe(true);
		expect(nextTooltipHovered(false, true)).toBe(false);
	});

	it("drops the hover when the tooltip can no longer show", () => {
		expect(nextTooltipHovered(true, false)).toBe(false);
	});

	it("stays closed after hover, select and deselect", () => {
		let hovered = true;
		hovered = nextTooltipHovered(hovered, false);
		hovered = nextTooltipHovered(hovered, true);
		expect(hovered && true).toBe(false);
	});
});
