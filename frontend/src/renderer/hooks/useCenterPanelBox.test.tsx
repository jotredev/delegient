import { act, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { useCenterPanelBox } from "./useCenterPanelBox";

describe("useCenterPanelBox", () => {
	let host: HTMLElement;
	let panel: HTMLElement;
	let rect: ReturnType<typeof vi.fn>;
	let computed: ReturnType<typeof vi.spyOn>;

	beforeEach(() => {
		vi.useFakeTimers({ toFake: ["requestAnimationFrame", "cancelAnimationFrame"] });
		host = document.createElement("div");
		panel = document.createElement("div");
		panel.className = "center-panel-surface";
		host.append(panel);
		document.body.append(host);
		rect = vi.fn(() => new DOMRect(10, 20, 300, 200));
		panel.getBoundingClientRect = rect as never;
		computed = vi.spyOn(window, "getComputedStyle").mockReturnValue({ borderRadius: "12px" } as CSSStyleDeclaration);
	});

	afterEach(() => {
		computed.mockRestore();
		host.remove();
		vi.useRealTimers();
	});

	it("measures the panel once per frame however many resize events arrive", () => {
		const { result } = renderHook(useCenterPanelBox);
		expect(result.current).toMatchObject({ left: 10, top: 20, right: 310, bottom: 220, radius: "12px" });
		rect.mockClear();
		act(() => {
			for (let i = 0; i < 25; i++) window.dispatchEvent(new Event("resize"));
		});
		expect(rect).not.toHaveBeenCalled();
		act(() => {
			vi.advanceTimersToNextFrame();
		});
		expect(rect).toHaveBeenCalledTimes(1);
	});

	it("reads the computed radius once until the panel's classes change or a transition ends", () => {
		renderHook(useCenterPanelBox);
		const initial = computed.mock.calls.length;
		for (let i = 0; i < 3; i++) {
			act(() => {
				window.dispatchEvent(new Event("resize"));
				vi.advanceTimersToNextFrame();
			});
		}
		expect(computed.mock.calls.length).toBe(initial);

		act(() => {
			host.classList.add("sidebar-hidden");
			window.dispatchEvent(new Event("resize"));
			vi.advanceTimersToNextFrame();
		});
		expect(computed.mock.calls.length).toBeGreaterThan(initial);

		const afterToggle = computed.mock.calls.length;
		act(() => {
			document.dispatchEvent(new Event("transitionend"));
			vi.advanceTimersToNextFrame();
		});
		expect(computed.mock.calls.length).toBeGreaterThan(afterToggle);
	});
});
