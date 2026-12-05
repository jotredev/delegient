import type * as React from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useSegmentedMotion } from "./use-segmented-motion";

// Shared mocks: effects run synchronously and their cleanups are kept for the unmount test.
const mocks = vi.hoisted(() => ({
	reduced: false,
	cleanups: [] as (() => void)[],
	state: {
		previousValue: null as string | null,
		value: "",
		display: "reveal",
		hidden: false,
		controls: [] as unknown[],
		slidingUntil: 0,
		reducedMotion: false,
	},
	animate: vi.fn(),
	stop: vi.fn(),
}));

vi.mock("motion", () => ({ animate: mocks.animate }));
vi.mock("motion/react", () => ({ useReducedMotion: () => mocks.reduced }));
vi.mock("react", async (importOriginal) => {
	const actual = await importOriginal<typeof React>();
	const run = (effect: () => void | (() => void)) => {
		const cleanup = effect();
		if (cleanup) {
			mocks.cleanups.push(cleanup);
		}
	};
	return {
		...actual,
		useLayoutEffect: run,
		useEffect: run,
		useRef: () => ({ current: mocks.state }),
	};
});

// Easings of the mockups as cubic-bezier curves.
const POWER3_OUT = [0.215, 0.61, 0.355, 1];
const POWER2_OUT = [0.25, 0.46, 0.45, 0.94];
const BACK_OUT = [0.34, 1.56, 0.64, 1];
const INSTANT = { duration: 0 };

/** Builds a fake option with the two child wrappers the hook animates. */
function makeItem(offsetLeft: number, offsetWidth: number, on: boolean, offsetTop = 0, offsetHeight = 0) {
	const label = { name: "label", style: { removeProperty: vi.fn() } };
	const icon = { name: "icon", style: { removeProperty: vi.fn() } };
	return {
		offsetLeft,
		offsetWidth,
		offsetTop,
		offsetHeight,
		on,
		style: { removeProperty: vi.fn() },
		label,
		icon,
		querySelector: (selector: string) => (selector === "[data-segmented-label]" ? label : icon),
	};
}

// Fake option as built by `makeItem`.
type Item = ReturnType<typeof makeItem>;

/** Builds a fake root holding the items. */
function makeRoot(items: Item[]) {
	return {
		clientWidth: 200,
		querySelectorAll: () => items,
		querySelector: (selector: string) => (selector === "[data-segmented-selected]" ? (items.find((item) => item.on) ?? null) : null),
	};
}

const observer = { observe: vi.fn(), disconnect: vi.fn() };
// Callback the hook gave to the fake ResizeObserver.
let observerCallback: (() => void) | undefined;

/** Calls the hook through a component-shaped function. */
function useHarness(
	items: Item[],
	value: string,
	display: "reveal" | "full",
	indicator: object | null = { name: "indicator" },
	root = makeRoot(items),
	axis?: "x" | "both",
) {
	const rootRef = { current: root } as unknown as React.RefObject<HTMLDivElement>;
	const indicatorRef = { current: indicator } as unknown as React.RefObject<HTMLSpanElement>;
	useSegmentedMotion({ rootRef, indicatorRef, value, display, axis });
	return indicator;
}

describe("useSegmentedMotion", () => {
	beforeEach(() => {
		vi.clearAllMocks();
		mocks.reduced = false;
		mocks.cleanups.length = 0;
		mocks.state.previousValue = null;
		mocks.state.hidden = false;
		mocks.state.controls = [];
		mocks.state.slidingUntil = 0;
		mocks.animate.mockImplementation(() => ({ stop: mocks.stop }));
		vi.stubGlobal(
			"ResizeObserver",
			class {
				constructor(callback: () => void) {
					observerCallback = callback;
				}

				observe = observer.observe;

				disconnect = observer.disconnect;
			},
		);
	});

	/** Calls of `animate` that really move something (a duration above zero). */
	const animated = () => mocks.animate.mock.calls.filter(([, , options]) => options.duration > 0);

	it("paints the first render with instant animations only", () => {
		const items = [makeItem(4, 40, false), makeItem(44, 112, true)];
		const indicator = useHarness(items, "b", "reveal");

		expect(mocks.animate).toHaveBeenCalledWith(items[0], { width: 40 }, INSTANT);
		expect(mocks.animate).toHaveBeenCalledWith(items[1], { width: 152 }, INSTANT);
		expect(mocks.animate).toHaveBeenCalledWith(indicator, { x: 44, width: 112, opacity: 1 }, INSTANT);
		expect(animated()).toHaveLength(0);
		expect(mocks.state.previousValue).toBe("b");
	});

	it("animates widths, indicator, label and icon when the value changes in reveal mode", () => {
		mocks.state.previousValue = "a";
		const items = [makeItem(4, 40, false), makeItem(44, 112, true)];
		const indicator = useHarness(items, "b", "reveal");

		expect(mocks.animate).toHaveBeenCalledWith(items[1], { width: 152 }, expect.objectContaining({ duration: 0.45, ease: POWER3_OUT }));
		expect(mocks.animate).toHaveBeenCalledWith(items[0], { width: 40 }, expect.objectContaining({ duration: 0.45, ease: POWER3_OUT }));
		const activeTween = mocks.animate.mock.calls.find(([target]) => target === items[1]);
		activeTween?.[2].onUpdate();
		expect(mocks.animate).toHaveBeenCalledWith(indicator, { x: 44, width: 112 }, INSTANT);
		const before = mocks.animate.mock.calls.length;
		activeTween?.[2].onComplete();
		expect(mocks.animate).toHaveBeenCalledTimes(before + 1);

		expect(mocks.animate).toHaveBeenCalledWith(
			items[1].label,
			{ opacity: [0, 1], x: [-6, 0] },
			expect.objectContaining({ duration: 0.35, delay: 0.08, ease: POWER2_OUT }),
		);
		const labelCall = mocks.animate.mock.calls.find(([target]) => target === items[1].label);
		labelCall?.[2].onComplete();
		expect(items[1].label.style.removeProperty).toHaveBeenCalledWith("transform");

		expect(mocks.animate).toHaveBeenCalledWith(
			items[1].icon,
			{ rotate: [-60, 0], scale: [0.7, 1] },
			expect.objectContaining({ duration: 0.5, ease: BACK_OUT }),
		);
		const iconCall = mocks.animate.mock.calls.find(([target]) => target === items[1].icon);
		iconCall?.[2].onComplete();
		["rotate", "scale", "transform"].forEach((property) => expect(items[1].icon.style.removeProperty).toHaveBeenCalledWith(property));
	});

	it("stops running animations before a new one starts", () => {
		mocks.state.previousValue = "a";
		mocks.state.controls = [{ stop: mocks.stop }];
		useHarness([makeItem(4, 40, false), makeItem(44, 112, true)], "b", "reveal");

		expect(mocks.stop).toHaveBeenCalledTimes(1);
	});

	it("only slides the indicator with display full", () => {
		mocks.state.previousValue = "a";
		const items = [makeItem(4, 60, false), makeItem(64, 80, true)];
		const indicator = useHarness(items, "b", "full");

		expect(mocks.animate).toHaveBeenCalledWith(indicator, { x: 64, width: 80, opacity: 1 }, expect.objectContaining({ duration: 0.45, ease: POWER3_OUT }));
		expect(mocks.animate).not.toHaveBeenCalledWith(items[0], expect.anything(), expect.anything());
	});

	it("clears inline widths left by reveal when display is full", () => {
		mocks.state.previousValue = "a";
		const items = [makeItem(4, 60, false), makeItem(64, 80, true)];
		useHarness(items, "b", "full");
		items.forEach((item) => expect(item.style.removeProperty).toHaveBeenCalledWith("width"));

		items.forEach((item) => item.style.removeProperty.mockClear());
		mocks.state.previousValue = "b";
		useHarness(items, "b", "full");
		items.forEach((item) => expect(item.style.removeProperty).toHaveBeenCalledWith("width"));
	});

	it("useSegmentedMotion measures links marked as segmented items", () => {
		const items = [makeItem(4, 100, false, 4, 80), makeItem(104, 100, true, 4, 80)];
		const root = makeRoot(items);
		const querySelectorAll = vi.spyOn(root, "querySelectorAll");
		const indicator = useHarness(items, "b", "full", { name: "indicator" }, root, "both");

		expect(querySelectorAll).toHaveBeenCalledWith("[data-segmented-item]");
		expect(mocks.animate).toHaveBeenCalledWith(indicator, { x: 104, y: 4, width: 100, height: 80, opacity: 1 }, INSTANT);
	});

	it("slides the background in both directions when the grid has several rows", () => {
		mocks.state.previousValue = "a";
		const items = [makeItem(4, 100, false, 4, 80), makeItem(4, 100, true, 90, 80)];
		const indicator = useHarness(items, "b", "full", { name: "indicator" }, undefined, "both");

		expect(mocks.animate).toHaveBeenCalledWith(indicator, { x: 4, y: 90, width: 100, height: 80, opacity: 1 }, expect.objectContaining({ duration: 0.45 }));
	});

	it("only sets values with reduced motion", () => {
		mocks.reduced = true;
		mocks.state.previousValue = "a";
		const items = [makeItem(4, 40, false), makeItem(44, 112, true)];
		useHarness(items, "b", "reveal");

		expect(mocks.animate).toHaveBeenCalled();
		expect(animated()).toHaveLength(0);
	});

	it("ignores the first observer callback so it never snaps a running animation", () => {
		const items = [makeItem(4, 40, false), makeItem(44, 112, true)];
		useHarness(items, "b", "reveal");
		mocks.animate.mockClear();
		mocks.state.controls = [{ stop: mocks.stop }];

		observerCallback?.();

		expect(mocks.animate).not.toHaveBeenCalled();
		expect(mocks.stop).not.toHaveBeenCalled();
	});

	it("on a real resize recomputes the widths, stops the animations and sets the final state", () => {
		const items = [makeItem(4, 40, false), makeItem(44, 112, true)];
		const root = makeRoot(items);
		const indicator = useHarness(items, "b", "reveal", { name: "indicator" }, root);
		observerCallback?.();
		mocks.animate.mockClear();
		mocks.state.controls = [{ stop: mocks.stop }];
		root.clientWidth = 300;

		observerCallback?.();

		expect(mocks.stop).toHaveBeenCalledTimes(1);
		expect(mocks.animate).toHaveBeenCalledWith(items[1], { width: 252 }, INSTANT);
		expect(mocks.animate).toHaveBeenCalledWith(indicator, { x: 44, width: 112, opacity: 1 }, INSTANT);
	});

	it("on a resize with display full only repositions the background", () => {
		const items = [makeItem(4, 60, false), makeItem(64, 80, true)];
		useHarness(items, "b", "full");
		observerCallback?.();
		mocks.animate.mockClear();
		items.forEach((item) => item.style.removeProperty.mockClear());
		observerCallback?.();

		expect(mocks.animate).toHaveBeenCalledTimes(1);
		expect(mocks.animate).toHaveBeenCalledWith(expect.anything(), { x: 64, width: 80, opacity: 1 }, INSTANT);
		items.forEach((item) => expect(item.style.removeProperty).toHaveBeenCalledWith("width"));
	});

	it("carries a slide on when choosing an option resizes the root mid-slide", () => {
		// The chosen label turns bold, so the root resizes while the background is still sliding.
		mocks.state.previousValue = "a";
		const items = [makeItem(4, 60, false), makeItem(64, 80, true)];
		const indicator = useHarness(items, "b", "full");
		observerCallback?.();
		mocks.animate.mockClear();
		mocks.stop.mockClear();

		observerCallback?.();

		expect(animated()).toHaveLength(1);
		expect(mocks.animate).toHaveBeenCalledWith(indicator, { x: 64, width: 80, opacity: 1 }, expect.objectContaining({ duration: 0.45 }));
	});

	it("snaps on a resize once the slide has finished", () => {
		mocks.state.previousValue = "a";
		const items = [makeItem(4, 60, false), makeItem(64, 80, true)];
		useHarness(items, "b", "full");
		observerCallback?.();
		mocks.state.slidingUntil = 0;
		mocks.animate.mockClear();

		observerCallback?.();

		expect(animated()).toHaveLength(0);
	});

	it("does not replay label and icon when only the display changes", () => {
		mocks.state.previousValue = "b";
		const items = [makeItem(4, 40, false), makeItem(44, 112, true)];
		useHarness(items, "b", "reveal");

		expect(animated()).toHaveLength(0);
		expect(mocks.animate).toHaveBeenCalledWith(items[1], { width: 152 }, INSTANT);
	});

	it("ignores resizes when no option is active", () => {
		useHarness([makeItem(4, 40, false)], "a", "reveal");
		mocks.animate.mockClear();
		observerCallback?.();
		observerCallback?.();

		expect(mocks.animate).not.toHaveBeenCalled();
	});

	it("on unmount disconnects the observer and stops the animations", () => {
		mocks.state.previousValue = "a";
		useHarness([makeItem(4, 60, false), makeItem(64, 80, true)], "b", "full");
		expect(observer.observe).toHaveBeenCalled();
		mocks.stop.mockClear();

		mocks.cleanups.forEach((cleanup) => cleanup());
		expect(observer.disconnect).toHaveBeenCalled();
		expect(mocks.stop).toHaveBeenCalledTimes(1);
	});

	it("does nothing when the refs are empty or no option is active", () => {
		useHarness([makeItem(4, 40, false)], "a", "reveal", null);

		expect(mocks.animate).not.toHaveBeenCalled();
	});

	it("hides the background on the first paint when no option is chosen", () => {
		const indicator = useHarness([makeItem(4, 40, false)], "custom", "reveal");

		expect(mocks.animate).toHaveBeenCalledWith(indicator, { opacity: 0 }, INSTANT);
		expect(animated()).toHaveLength(0);
	});

	it("fades the background out when the chosen option goes away", () => {
		mocks.state.previousValue = "7d";
		const indicator = useHarness([makeItem(4, 40, false)], "custom", "reveal");

		expect(mocks.animate).toHaveBeenCalledWith(indicator, { opacity: 0 }, expect.objectContaining({ duration: 0.2, ease: POWER2_OUT }));
	});

	it("hides the background at once with reduced motion", () => {
		mocks.reduced = true;
		mocks.state.previousValue = "7d";
		const indicator = useHarness([makeItem(4, 40, false)], "custom", "reveal");

		expect(mocks.animate).toHaveBeenCalledWith(indicator, { opacity: 0 }, INSTANT);
		expect(animated()).toHaveLength(0);
	});

	it("brings the background back in place when an option is chosen again", () => {
		mocks.state.previousValue = "custom";
		mocks.state.hidden = true;
		const items = [makeItem(4, 60, false), makeItem(80, 60, true)];
		const indicator = useHarness(items, "30d", "full");

		expect(mocks.animate).toHaveBeenCalledWith(indicator, { x: 80, width: 60 }, INSTANT);
		expect(mocks.animate).toHaveBeenCalledWith(indicator, { opacity: 1 }, expect.objectContaining({ duration: 0.2 }));
		expect(animated()).toHaveLength(1);
		expect(mocks.state.hidden).toBe(false);
	});

	it("keeps the background hidden on resize with no option chosen", () => {
		useHarness([makeItem(4, 40, false)], "custom", "reveal");
		mocks.animate.mockClear();
		observerCallback?.();
		observerCallback?.();

		expect(mocks.animate).not.toHaveBeenCalled();
	});

	it("does not hide the background twice", () => {
		mocks.state.hidden = true;
		mocks.state.previousValue = "custom";
		const indicator = useHarness([makeItem(4, 40, false)], "other", "reveal");

		expect(mocks.animate).toHaveBeenCalledTimes(1);
		expect(mocks.animate).toHaveBeenCalledWith(indicator, { opacity: 0 }, INSTANT);
	});

	it("brings the background back at once with reduced motion", () => {
		mocks.reduced = true;
		mocks.state.previousValue = "custom";
		mocks.state.hidden = true;
		const indicator = useHarness([makeItem(4, 60, true)], "a", "full");

		expect(mocks.animate).toHaveBeenCalledWith(indicator, { opacity: 1 }, INSTANT);
		expect(animated()).toHaveLength(0);
	});

	it("restores full opacity when an animation follows an interrupted fade", () => {
		mocks.state.previousValue = "30d";
		const items = [makeItem(4, 60, false), makeItem(64, 80, true)];
		const indicator = useHarness(items, "7d", "full");

		expect(mocks.animate).toHaveBeenCalledWith(indicator, { opacity: 1 }, INSTANT);
		expect(mocks.animate).toHaveBeenCalledWith(indicator, { x: 64, width: 80, opacity: 1 }, expect.objectContaining({ duration: 0.45 }));
	});

	it("restores full opacity before the reveal animation too", () => {
		mocks.state.previousValue = "a";
		const indicator = useHarness([makeItem(4, 40, false), makeItem(44, 112, true)], "b", "reveal");

		expect(mocks.animate).toHaveBeenCalledWith(indicator, { opacity: 1 }, INSTANT);
	});
});
