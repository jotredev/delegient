import { describe, expect, it, vi } from "vitest";
import { createResizeChromeSync, createZoomSender, syncMacWindowButtons } from "./window-chrome";

describe("native macOS header alignment", () => {
	it.each([0.75, 1, 1.25, 1.5])("centers unscaled native buttons at zoom %s", (zoom) => {
		const window = { isDestroyed: () => false, isFullScreen: () => false, getWindowButtonPosition: (): { x: number; y: number } | null => null, setWindowButtonPosition: vi.fn() };
		syncMacWindowButtons(window, { isDestroyed: () => false, getZoomFactor: () => zoom });
		const position = window.setWindowButtonPosition.mock.calls[0][0];
		expect(Math.abs(position.y + 7 - 25 * zoom)).toBeLessThanOrEqual(0.5);
		expect(position.x).toBe(19);
	});
	it("moves the buttons 2px right for Interface v2's wider edges, on the same row", () => {
		const window = { isDestroyed: () => false, isFullScreen: () => false, getWindowButtonPosition: (): { x: number; y: number } | null => null, setWindowButtonPosition: vi.fn() };
		syncMacWindowButtons(window, { isDestroyed: () => false, getZoomFactor: () => 1 }, 2);
		expect(window.setWindowButtonPosition).toHaveBeenCalledWith({ x: 21, y: 18 });
	});
	it("avoids reconfiguring the native view when zoom has not changed", () => {
		const window = { isDestroyed: () => false, isFullScreen: () => false, getWindowButtonPosition: (): { x: number; y: number } | null => null, setWindowButtonPosition: vi.fn() };
		const shell = { isDestroyed: () => false, getZoomFactor: () => 1 };
		window.getWindowButtonPosition = () => window.setWindowButtonPosition.mock.calls.at(-1)?.[0] ?? null;
		syncMacWindowButtons(window, shell);
		syncMacWindowButtons(window, shell);
		expect(window.setWindowButtonPosition).toHaveBeenCalledTimes(1);
	});
	it.each(["fullscreen", "closed-window", "closed-shell"])("does not reposition %s", (state) => {
		const window = { isDestroyed: () => state === "closed-window", isFullScreen: () => state === "fullscreen", getWindowButtonPosition: (): { x: number; y: number } | null => null, setWindowButtonPosition: vi.fn() };
		syncMacWindowButtons(window, { isDestroyed: () => state === "closed-shell", getZoomFactor: () => 1 });
		expect(window.setWindowButtonPosition).not.toHaveBeenCalled();
	});
});

describe("createZoomSender", () => {
	it("sends window:zoom once for an unchanged factor and again when it changes", () => {
		let zoom = 1;
		const shell = { isDestroyed: () => false, getZoomFactor: () => zoom, send: vi.fn() };
		const sendZoom = createZoomSender(shell);
		sendZoom(false);
		sendZoom(false);
		expect(shell.send).toHaveBeenCalledTimes(1);
		expect(shell.send).toHaveBeenCalledWith("window:zoom", 1);
		zoom = 1.25;
		sendZoom(false);
		expect(shell.send).toHaveBeenCalledTimes(2);
		expect(shell.send).toHaveBeenLastCalledWith("window:zoom", 1.25);
	});
	it("always sends when forced", () => {
		const shell = { isDestroyed: () => false, getZoomFactor: () => 1, send: vi.fn() };
		const sendZoom = createZoomSender(shell);
		sendZoom(true);
		sendZoom(true);
		expect(shell.send).toHaveBeenCalledTimes(2);
	});
});

describe("createResizeChromeSync", () => {
	it("debounces a burst of resizes into one sync", () => {
		vi.useFakeTimers();
		try {
			const sync = vi.fn();
			const resize = createResizeChromeSync(sync, 120);
			resize.schedule();
			vi.advanceTimersByTime(100);
			resize.schedule();
			vi.advanceTimersByTime(100);
			expect(sync).not.toHaveBeenCalled();
			vi.advanceTimersByTime(20);
			expect(sync).toHaveBeenCalledTimes(1);
			expect(sync).toHaveBeenCalledWith(false);
		} finally {
			vi.useRealTimers();
		}
	});
	it("flush cancels the pending timer and syncs immediately", () => {
		vi.useFakeTimers();
		try {
			const sync = vi.fn();
			const resize = createResizeChromeSync(sync, 120);
			resize.schedule();
			resize.flush();
			expect(sync).toHaveBeenCalledTimes(1);
			vi.runAllTimers();
			expect(sync).toHaveBeenCalledTimes(1);
		} finally {
			vi.useRealTimers();
		}
	});
	it("cancel drops the pending sync", () => {
		vi.useFakeTimers();
		try {
			const sync = vi.fn();
			const resize = createResizeChromeSync(sync, 120);
			resize.schedule();
			resize.cancel();
			vi.runAllTimers();
			expect(sync).not.toHaveBeenCalled();
		} finally {
			vi.useRealTimers();
		}
	});
});
