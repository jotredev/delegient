import * as React from "react";
import { animate } from "motion";
import type { AnimationPlaybackControls } from "motion";
import { useReducedMotion } from "motion/react";
import { SEGMENTED_MOTION } from "../constants";
import { getIndicatorRect } from "../helpers/get-indicator-rect";
import { getRevealWidths } from "../helpers/get-reveal-widths";

// Options of the hook: the refs it measures and the value and display mode it follows.
interface UseSegmentedMotionOptions {
	/** Root element holding the options (`[data-segmented-item]`). */
	rootRef: React.RefObject<HTMLElement | null>;
	/** Background that slides under the chosen option. */
	indicatorRef: React.RefObject<HTMLSpanElement | null>;
	/** Value of the chosen option; a change triggers the animation. */
	value: string;
	/** `reveal` shows the name only on the chosen option; `full` shows every name. */
	display: "reveal" | "full";
	/** `x` moves the background sideways only (one row); `both` also moves it up and down (a grid with several rows). Default `x`. */
	axis?: "x" | "both";
}

// Latest values the resize observer needs, kept in a ref so the observer is created once per mount.
interface MotionState {
	previousValue: string | null;
	value: string;
	display: "reveal" | "full";
	axis: "x" | "both";
	// True while the background is hidden because no option is chosen.
	hidden: boolean;
	// Animations in flight, stopped (keeping the value they reached) when a new run or the unmount replaces them.
	controls: AnimationPlaybackControls[];
	// When the current slide ends (performance.now() ms); a resize before then retargets it instead of snapping.
	slidingUntil: number;
	reducedMotion: boolean;
	// Width of the root when the options were last placed; see the observer's first report.
	paintedWidth: number;
}

// Everything measured from the DOM at a given moment.
interface Measure {
	items: HTMLElement[];
	active: HTMLElement;
	widths: number[];
}

/** Reads the options (buttons or links marked `data-segmented-item`), the chosen one and (with `reveal`) the widths they must have right now. */
function measure(root: HTMLElement, display: "reveal" | "full"): Measure | null {
	const items = Array.from(root.querySelectorAll<HTMLElement>("[data-segmented-item]"));
	const active = root.querySelector<HTMLElement>("[data-segmented-selected]");
	const activeIndex = active ? items.indexOf(active) : -1;
	if (!active || activeIndex < 0) {
		return null;
	}
	const widths = display === "reveal" ? getRevealWidths(root.clientWidth, items.length, activeIndex) : [];
	return { items, active, widths };
}

/**
 * Writes the values into the element's style right now. `animate(..., { duration: 0 })` only lands on
 * the next frame, so a measure taken straight after it (the background reads the chosen option's
 * width) would see the old widths and leave the background misplaced. The zero-length animation
 * still runs afterwards so motion keeps tracking the same values for the next slide.
 */
function set(element: Element, values: Record<string, number>) {
	const { style } = element as HTMLElement;
	if (style) {
		const { x, y, width, height, opacity } = values;
		if (width !== undefined) style.width = `${width}px`;
		if (height !== undefined) style.height = `${height}px`;
		if (opacity !== undefined) style.opacity = String(opacity);
		if (x !== undefined || y !== undefined) style.transform = `translate${y === undefined ? "X" : ""}(${x ?? 0}px${y === undefined ? "" : `, ${y}px`})`;
	}
	animate(element, values, { duration: 0 });
}

/** Removes the inline style properties a finished animation left behind (the equivalent of GSAP's `clearProps`). */
function clearStyle(elements: Element | Element[], ...properties: string[]) {
	[elements].flat().forEach((element) => {
		const { style } = element as HTMLElement;
		properties.forEach((property) => style.removeProperty(property));
	});
}

/** Stops every running animation, keeping the value they reached (the equivalent of `gsap.killTweensOf`). */
function stopAll(controls: AnimationPlaybackControls[]) {
	controls.splice(0).forEach((control) => control.stop());
}

/** Sets the widths of the options without animating: fixed with `reveal`, cleared with `full`. */
function paintItems({ items, widths }: Measure, display: string) {
	if (display === "reveal") {
		items.forEach((item, index) => set(item, { width: widths[index] }));
	} else {
		clearStyle(items, "width");
	}
}

/** Sets the final state without animating: widths (with `reveal`) and the visible background. */
function paint(indicator: HTMLElement, measured: Measure, display: string, axis: "x" | "both") {
	paintItems(measured, display);
	set(indicator, { ...getIndicatorRect(measured.active, axis), opacity: 1 });
}

/** Fades the background to `opacity`, or sets it at once when `instant` is true. */
function fadeTo(indicator: HTMLElement, opacity: 0 | 1, instant: boolean, controls: AnimationPlaybackControls[]) {
	if (instant) {
		set(indicator, { opacity });
		return;
	}
	controls.push(animate(indicator, { opacity }, SEGMENTED_MOTION.fade));
}

/** Animates to the chosen option: widths, background, name and icon with `reveal`, only the background with `full`. */
function slideTo(indicator: HTMLElement, { items, active, widths }: Measure, display: string, axis: "x" | "both", controls: AnimationPlaybackControls[]) {
	const { indicator: slide, label, icon } = SEGMENTED_MOTION;
	const place = () => set(indicator, getIndicatorRect(active, axis));
	stopAll(controls);
	// A fade interrupted by the previous run can leave the background half transparent.
	set(indicator, { opacity: 1 });
	if (display !== "reveal") {
		clearStyle(items, "width");
		controls.push(animate(indicator, { ...getIndicatorRect(active, axis), opacity: 1 }, slide));
		return;
	}
	items.forEach((item, index) => {
		controls.push(
			animate(
				item,
				{ width: widths[index] },
				{
					duration: slide.duration,
					ease: slide.ease,
					...(item === active ? { onUpdate: place, onComplete: place } : {}),
				},
			),
		);
	});
	const labelElement = active.querySelector<HTMLElement>("[data-segmented-label]");
	const iconElement = active.querySelector<HTMLElement>("[data-segmented-icon]");
	if (labelElement) {
		controls.push(animate(labelElement, { opacity: [0, 1], x: [-6, 0] }, { ...label, onComplete: () => clearStyle(labelElement, "transform") }));
	}
	if (iconElement) {
		controls.push(
			animate(
				iconElement,
				{ rotate: [icon.from.rotate, 0], scale: [icon.from.scale, 1] },
				{
					duration: icon.duration,
					ease: icon.ease,
					onComplete: () => clearStyle(iconElement, "rotate", "scale", "transform"),
				},
			),
		);
	}
}

/**
 * Moves the selector's background to the chosen option and, with `reveal`, resizes the options
 * and shows the chosen name and icon. The first paint, a resize, a change of display and reduced
 * motion only set values; with no chosen option the background fades out and comes back in place; animations are stopped (keeping their value) on unmount.
 */
export function useSegmentedMotion({ rootRef, indicatorRef, value, display, axis = "x" }: UseSegmentedMotionOptions): void {
	const reducedMotion = Boolean(useReducedMotion());
	const state = React.useRef<MotionState>({
		previousValue: null,
		value,
		display,
		axis,
		hidden: false,
		controls: [],
		slidingUntil: 0,
		reducedMotion,
		paintedWidth: -1,
	});

	React.useLayoutEffect(() => {
		const root = rootRef.current;
		const indicator = indicatorRef.current;
		const { current } = state;
		const changed = current.previousValue !== null && current.previousValue !== value;
		current.value = value;
		current.display = display;
		current.axis = axis;
		current.previousValue = value;
		current.reducedMotion = reducedMotion;
		if (!root || !indicator) {
			return undefined;
		}
		const measured = measure(root, display);
		current.paintedWidth = root.clientWidth;
		if (!measured && current.hidden) {
			// A fade interrupted by the previous run can leave the background half transparent.
			set(indicator, { opacity: 0 });
			return undefined;
		}
		const wasHidden = current.hidden;
		current.hidden = !measured;
		const { controls } = current;
		if (!measured) {
			fadeTo(indicator, 0, !changed || reducedMotion, controls);
		} else if (wasHidden) {
			paintItems(measured, display);
			set(indicator, getIndicatorRect(measured.active, axis));
			fadeTo(indicator, 1, reducedMotion, controls);
		} else if (changed && !reducedMotion) {
			current.slidingUntil = performance.now() + SEGMENTED_MOTION.indicator.duration * 1000;
			slideTo(indicator, measured, display, axis, controls);
		} else {
			paint(indicator, measured, display, axis);
		}
		return () => {
			stopAll(controls);
		};
	}, [rootRef, indicatorRef, value, display, axis, reducedMotion]);

	React.useEffect(() => {
		const root = rootRef.current;
		const indicator = indicatorRef.current;
		if (!root || !indicator) {
			return undefined;
		}
		let first = true;
		const observer = new ResizeObserver(() => {
			// The initial report only repeats what was just painted, unless the width settled in between.
			if (first) {
				first = false;
				if (root.clientWidth === state.current.paintedWidth) return;
			}
			const latest = state.current;
			const measured = measure(root, latest.display);
			if (!measured) {
				return;
			}
			// Choosing an option can resize the root itself (its label turns bold), which lands here
			// mid-slide: carry the slide on to the new place rather than snapping, which read as no
			// animation at all.
			if (!latest.reducedMotion && performance.now() < latest.slidingUntil) {
				slideTo(indicator, measured, latest.display, latest.axis, latest.controls);
				return;
			}
			stopAll(state.current.controls);
			paint(indicator, measured, latest.display, latest.axis);
		});
		observer.observe(root);
		return () => observer.disconnect();
	}, [rootRef, indicatorRef]);
}
