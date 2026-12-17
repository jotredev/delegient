import { describe, expect, it, vi } from "vitest";
import { observeEdgeFade, syncEdgeFade } from "./useEdgeFade";

function scroller(layout: { scrollTop?: number; scrollLeft?: number; scrollHeight?: number; clientHeight?: number; scrollWidth?: number; clientWidth?: number }) {
	const element = document.createElement("div");
	for (const [key, value] of Object.entries(layout)) Object.defineProperty(element, key, { configurable: true, value });
	return element;
}

describe("syncEdgeFade", () => {
	it("fades no edge of a scroller that fits", () => {
		const element = scroller({ scrollTop: 0, scrollHeight: 100, clientHeight: 100 });
		syncEdgeFade(element);
		expect(element).not.toHaveAttribute("data-fade-start");
		expect(element).not.toHaveAttribute("data-fade-end");
	});

	it("fades only the edges with content past them", () => {
		const top = scroller({ scrollTop: 0, scrollHeight: 300, clientHeight: 100 });
		syncEdgeFade(top);
		expect(top).not.toHaveAttribute("data-fade-start");
		expect(top).toHaveAttribute("data-fade-end");

		const end = scroller({ scrollTop: 200, scrollHeight: 300, clientHeight: 100 });
		syncEdgeFade(end);
		expect(end).toHaveAttribute("data-fade-start");
		expect(end).not.toHaveAttribute("data-fade-end");
	});

	it("reads the horizontal axis and can hold the end fade off", () => {
		const strip = scroller({ scrollLeft: 50, scrollWidth: 400, clientWidth: 200 });
		syncEdgeFade(strip, "x");
		expect(strip).toHaveAttribute("data-fade-start");
		expect(strip).toHaveAttribute("data-fade-end");

		syncEdgeFade(strip, "x", true);
		expect(strip).not.toHaveAttribute("data-fade-end");
	});
});

describe("observeEdgeFade visibility checks", () => {
	function observed(layout: Parameters<typeof scroller>[0]) {
		const element = scroller(layout);
		const checkVisibility = vi.fn(() => true);
		Object.defineProperty(element, "checkVisibility", { configurable: true, value: checkVisibility });
		const stop = observeEdgeFade(element);
		return { element, checkVisibility, stop };
	}

	it("skips the style-walking visibility check while the scroller has a size", () => {
		const { element, checkVisibility, stop } = observed({ scrollTop: 0, scrollHeight: 300, clientHeight: 100, clientWidth: 80 });
		element.dispatchEvent(new Event("scroll"));
		expect(checkVisibility).not.toHaveBeenCalled();
		expect(element).toHaveAttribute("data-fade-end");
		stop();
	});

	it("still asks whether a zero-sized scroller is rendered, and keeps its fades when it is not", () => {
		const { element, checkVisibility, stop } = observed({ scrollTop: 0, scrollHeight: 300, clientHeight: 100, clientWidth: 80 });
		element.dispatchEvent(new Event("scroll"));
		expect(element).toHaveAttribute("data-fade-end");
		Object.defineProperty(element, "clientHeight", { configurable: true, value: 0 });
		checkVisibility.mockReturnValue(false);
		element.dispatchEvent(new Event("scroll"));
		expect(checkVisibility).toHaveBeenCalled();
		expect(element).toHaveAttribute("data-fade-end");
		stop();
	});
});
