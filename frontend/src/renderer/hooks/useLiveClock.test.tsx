import { act, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { subscribeLiveClock, useLiveNow } from "./useLiveClock";

function Clock({ id }: { id: string }) {
	return <span data-testid={id}>{useLiveNow()}</span>;
}

beforeEach(() => {
	vi.useFakeTimers();
	vi.setSystemTime(new Date("2026-12-09T12:00:00Z"));
});
afterEach(() => {
	vi.useRealTimers();
	Object.defineProperty(document, "hidden", { configurable: true, value: false });
});

describe("useLiveNow", () => {
	it("ticks once a second and shares one interval between components", () => {
		const spy = vi.spyOn(globalThis, "setInterval");
		render(<><Clock id="a" /><Clock id="b" /></>);
		expect(spy).toHaveBeenCalledTimes(1);
		const first = Number(screen.getByTestId("a").textContent);
		act(() => void vi.advanceTimersByTime(3000));
		expect(Number(screen.getByTestId("a").textContent)).toBe(first + 3000);
		expect(screen.getByTestId("b").textContent).toBe(screen.getByTestId("a").textContent);
		spy.mockRestore();
	});

	it("stops its interval when the last subscriber leaves", () => {
		const clear = vi.spyOn(globalThis, "clearInterval");
		const { unmount } = render(<Clock id="a" />);
		unmount();
		expect(clear).toHaveBeenCalledTimes(1);
		expect(vi.getTimerCount()).toBe(0);
		clear.mockRestore();
	});

	it("does not notify while the window is hidden", () => {
		const listener = vi.fn();
		const stop = subscribeLiveClock(listener);
		Object.defineProperty(document, "hidden", { configurable: true, value: true });
		act(() => void vi.advanceTimersByTime(3000));
		expect(listener).not.toHaveBeenCalled();
		Object.defineProperty(document, "hidden", { configurable: true, value: false });
		act(() => void vi.advanceTimersByTime(1000));
		expect(listener).toHaveBeenCalledTimes(1);
		stop();
	});
});
