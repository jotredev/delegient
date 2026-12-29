import { render } from "@testing-library/react";
import { createRef } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";

const { reduced } = vi.hoisted(() => ({ reduced: { value: false } }));
vi.mock("motion/react", async (importOriginal) => ({
	...(await importOriginal<typeof import("motion/react")>()),
	useReducedMotion: () => reduced.value,
}));
vi.mock("@xyflow/react", async (importOriginal) => ({
	...(await importOriginal<typeof import("@xyflow/react")>()),
	EdgeLabelRenderer: ({ children }: { children: React.ReactNode }) => <>{children}</>,
}));

import { WorkflowPulses } from "./WorkflowPulses";

const cancel = vi.fn();
const animate = vi.fn((_frames: Keyframe[], _options: KeyframeAnimationOptions) => ({ cancel }));

function pathRef() {
	const ref = createRef<SVGPathElement>();
	(ref as { current: unknown }).current = { getTotalLength: () => 100, getPointAtLength: (t: number) => ({ x: t, y: 0 }) };
	return ref;
}

beforeEach(() => {
	reduced.value = false;
	cancel.mockClear();
	animate.mockClear();
	HTMLElement.prototype.animate = animate as unknown as typeof HTMLElement.prototype.animate;
});

describe("WorkflowPulses", () => {
	it("starts one infinite linear animation per pulse", () => {
		render(<WorkflowPulses d="M0 0" pathRef={pathRef()} tone="working" />);
		expect(animate).toHaveBeenCalledTimes(1);
		expect(animate.mock.calls[0][1]).toMatchObject({ duration: 2200, iterations: Infinity, easing: "linear" });
	});

	it("staggers several pulses with negative delays", () => {
		render(<WorkflowPulses d="M0 0" pathRef={pathRef()} tone="working" count={2} durationMs={2400} />);
		expect(animate).toHaveBeenCalledTimes(2);
		expect(animate.mock.calls.map((c) => c[1].delay)).toEqual([-0, -1200]);
		expect(animate.mock.calls[0][1].duration).toBe(2400);
	});

	it("re-creates the animation when the path changes and cancels the old one", () => {
		const ref = pathRef();
		const { rerender } = render(<WorkflowPulses d="M0 0" pathRef={ref} tone="working" />);
		rerender(<WorkflowPulses d="M0 0 L10 10" pathRef={ref} tone="working" />);
		expect(cancel).toHaveBeenCalledTimes(1);
		expect(animate).toHaveBeenCalledTimes(2);
	});

	it("cancels on unmount", () => {
		const { unmount } = render(<WorkflowPulses d="M0 0" pathRef={pathRef()} tone="working" count={2} />);
		unmount();
		expect(cancel).toHaveBeenCalledTimes(2);
	});

	it("renders nothing under reduced motion", () => {
		reduced.value = true;
		const { container } = render(<WorkflowPulses d="M0 0" pathRef={pathRef()} tone="working" />);
		expect(container.querySelector("[data-workflow-pulse]")).toBeNull();
		expect(animate).not.toHaveBeenCalled();
	});

	it("never animates anything but transform", () => {
		render(<WorkflowPulses d="M0 0" pathRef={pathRef()} tone="working" />);
		for (const frame of animate.mock.calls[0][0]) {
			expect(Object.keys(frame).filter((key) => key !== "offset")).toEqual(["transform"]);
		}
	});
});
