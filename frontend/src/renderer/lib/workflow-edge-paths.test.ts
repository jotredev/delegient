import { describe, expect, it } from "vitest";
import { curvePath, pulseKeyframes, pulseOffsets, railPath, returnPath, spinePath } from "./workflow-edge-paths";

describe("workflow edge paths", () => {
	it("curvePath starts at a and ends at b with a horizontal midpoint", () => {
		expect(curvePath({ x: 0, y: 10 }, { x: 100, y: 50 })).toBe("M0 10 C50 10 50 50 100 50");
	});

	it("spinePath goes down the left spine then right into the target", () => {
		expect(spinePath({ x: 14, y: 100 }, { x: 36, y: 200 })).toBe("M14 100 V192 Q14 200 22 200 H36");
	});

	it("spinePath uses a rail when the target is left of the spine", () => {
		expect(spinePath({ x: 50, y: 100 }, { x: 36, y: 200 })).toBe("M50 100 V109 H22 V200 H36");
	});

	it("railPath leaves right, runs on railX and returns right", () => {
		expect(railPath({ x: 240, y: 10 }, { x: 262, y: 90 }, 300)).toBe("M240 10 H292 Q300 10 300 18 V82 Q300 90 292 90 H262");
	});

	it("returnPath loops below both nodes and labels the curve midpoint", () => {
		const { d, label } = returnPath({ x: 400, y: 80 }, { x: 200, y: 120 });
		expect(d).toBe("M400 80 C400 154 200 154 200 120");
		expect(label).toEqual({ x: 300, y: 146 });
	});

	it("pulseKeyframes samples start and end points of the path", () => {
		const path = { getTotalLength: () => 100, getPointAtLength: (t: number) => ({ x: t, y: 2 * t }) } as unknown as SVGPathElement;
		const frames = pulseKeyframes(path, 4);
		expect(frames).toHaveLength(5);
		expect(frames[0]).toMatchObject({ transform: "translate3d(0px, 0px, 0)", offset: 0 });
		expect(frames[4]).toMatchObject({ transform: "translate3d(100px, 200px, 0)", offset: 1 });
		for (const frame of frames) expect(Object.keys(frame).sort()).toEqual(["offset", "transform"]);
	});

	it("pulseOffsets staggers evenly with negative delays", () => {
		expect(pulseOffsets(2, 2400)).toEqual([-0, -1200]);
		expect(pulseOffsets(1, 2200)).toEqual([-0]);
	});
});
