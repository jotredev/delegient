import { act, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { TooltipProvider } from "../tooltip";
import { Segmented } from "./segmented";
import { SegmentedItem } from "./subcomponents/segmented-item";

const PADDING = 4;
let containerWidth = 480;
let observers: Array<() => void> = [];

/** A tiny layout engine: options sit side by side from the padding, each as wide as its inline width. */
function px(element: HTMLElement) {
	return Number.parseFloat(element.style.width) || 0;
}

beforeEach(() => {
	containerWidth = 480;
	observers = [];
	vi.stubGlobal(
		"ResizeObserver",
		class {
			constructor(callback: () => void) {
				observers.push(callback);
			}
			observe() {}
			disconnect() {}
			unobserve() {}
		},
	);
	Object.defineProperty(HTMLElement.prototype, "clientWidth", { configurable: true, get: () => containerWidth });
	Object.defineProperty(HTMLElement.prototype, "offsetWidth", { configurable: true, get() { return px(this as HTMLElement); } });
	Object.defineProperty(HTMLElement.prototype, "offsetLeft", {
		configurable: true,
		get() {
			const self = this as HTMLElement;
			let left = PADDING;
			for (let sibling = self.previousElementSibling as HTMLElement | null; sibling; sibling = sibling.previousElementSibling as HTMLElement | null) {
				if (sibling.hasAttribute("data-segmented-item")) left += px(sibling);
			}
			return left;
		},
	});
});

afterEach(() => {
	vi.unstubAllGlobals();
	delete (HTMLElement.prototype as unknown as Record<string, unknown>).clientWidth;
	delete (HTMLElement.prototype as unknown as Record<string, unknown>).offsetWidth;
	delete (HTMLElement.prototype as unknown as Record<string, unknown>).offsetLeft;
});

function indicator() {
	return screen.getByRole("group", { name: "Detail" }).querySelector<HTMLElement>("span[aria-hidden='true']") as HTMLElement;
}

function expectAligned(name: string) {
	const selected = screen.getByRole("radio", { name });
	const bar = indicator();
	expect(Number.parseFloat(bar.style.width)).toBe(selected.offsetWidth);
	expect(bar.style.transform).toBe(`translateX(${selected.offsetLeft}px)`);
}

const NAMES = ["Summary", "Changes", "Git", "Time"];

function Bar({ value }: { value: string }) {
	return (
		<TooltipProvider>
			<Segmented aria-label="Detail" display="reveal" value={value}>
				{NAMES.map((name) => (
					<SegmentedItem key={name} startIcon={<svg aria-hidden="true" />} value={name}>
						{name}
					</SegmentedItem>
				))}
			</Segmented>
		</TooltipProvider>
	);
}

describe("Segmented indicator alignment", () => {
	it("sits under the chosen option on the very first paint", () => {
		render(<Bar value="Summary" />);
		expect(screen.getByRole("radio", { name: "Summary" }).offsetWidth).toBe(480 - 2 * PADDING - 3 * 40);
		expectAligned("Summary");
	});

	it("sits under a chosen option that is not the first", () => {
		render(<Bar value="Git" />);
		expectAligned("Git");
	});

	it("follows the chosen option when the container width changes", () => {
		render(<Bar value="Summary" />);
		containerWidth = 600;
		act(() => {
			// The first callback is the observer's initial report; the second is the real change.
			observers.forEach((callback) => callback());
			observers.forEach((callback) => callback());
		});
		expect(screen.getByRole("radio", { name: "Summary" }).offsetWidth).toBe(600 - 2 * PADDING - 3 * 40);
		expectAligned("Summary");
	});

	it("repaints when the width settled between the first paint and the observer's first report", () => {
		render(<Bar value="Summary" />);
		containerWidth = 600;
		act(() => observers.forEach((callback) => callback()));
		expectAligned("Summary");
	});
});
