// @vitest-environment node
import { EventEmitter } from "node:events";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { readMainWindowState, rememberMainWindow, restoreMainWindowBounds } from "./window-state";

const primary = {
	bounds: { x: 0, y: 0, width: 1920, height: 1080 },
	workArea: { x: 0, y: 28, width: 1920, height: 1012 },
};
const secondary = {
	bounds: { x: -1440, y: 0, width: 1440, height: 900 },
	workArea: { x: -1440, y: 28, width: 1440, height: 872 },
};

describe("restoreMainWindowBounds", () => {
	it("keeps the exact bounds on a connected secondary display", () => {
		const bounds = { x: -1040, y: 64, width: 1040, height: 740 };
		expect(restoreMainWindowBounds(bounds, primary, [primary, secondary])).toEqual(bounds);
	});

	it("centers the last size on the primary work area after disconnecting a display", () => {
		const bounds = { x: -1040, y: 64, width: 1040, height: 740 };
		expect(restoreMainWindowBounds(bounds, primary, [primary])).toEqual({ x: 440, y: 164, width: 1040, height: 740 });
	});

	it("fits bounds to the usable part of a display after its resolution shrinks", () => {
		expect(restoreMainWindowBounds({ x: -1000, y: 6, width: 1650, height: 1000 }, primary, [primary, secondary]))
			.toEqual(secondary.workArea);
	});
});

describe("main window state", () => {
	let path: string;
	let directory: string;

	beforeEach(() => {
		directory = mkdtempSync(join(tmpdir(), "delegient-window-state-"));
		path = join(directory, "main-window-state.json");
	});

	afterEach(() => {
		vi.useRealTimers();
		rmSync(directory, { recursive: true, force: true });
	});

	it("ignores missing, damaged or invalid state", () => {
		expect(readMainWindowState(path)).toBeUndefined();
		for (const raw of ["{", "null", JSON.stringify({ bounds: { x: 20, y: 30, width: 0, height: 800 }, maximized: false })]) {
			writeFileSync(path, raw);
			expect(readMainWindowState(path)).toBeUndefined();
		}
	});

	it("retains valid geometry when the optional zoom value is out of range", () => {
		const state = { bounds: { x: 816, y: 54, width: 1100, height: 800 }, maximized: false };
		writeFileSync(path, JSON.stringify({ ...state, zoomLevel: 999 }));
		expect(readMainWindowState(path)).toEqual(state);
	});

	it("saves the latest normal bounds after movement settles and flushes changes on close", () => {
		vi.useFakeTimers();
		let bounds = { x: 16, y: 48, width: 1100, height: 800 };
		let maximized = false;
		let zoomLevel = 0;
		const window = Object.assign(new EventEmitter(), {
			getNormalBounds: () => bounds,
			isDestroyed: () => false,
			isFullScreen: () => false,
			isMinimized: () => false,
			isMaximized: () => maximized,
		});

		rememberMainWindow(window, path, () => zoomLevel);
		window.emit("move");
		vi.advanceTimersByTime(200);
		bounds = { x: 816, y: 54, width: 1100, height: 800 };
		window.emit("resize");
		vi.advanceTimersByTime(299);
		expect(readMainWindowState(path)).toBeUndefined();
		vi.advanceTimersByTime(1);
		expect(readMainWindowState(path)).toEqual({ bounds, maximized: false, zoomLevel: 0 });

		maximized = true;
		zoomLevel = 1;
		window.emit("maximize");
		window.emit("close");
		expect(readMainWindowState(path)).toEqual({ bounds, maximized: true, zoomLevel: 1 });
		expect(vi.getTimerCount()).toBe(0);
	});

	it("keeps the last maximized state when closing a minimized window", () => {
		vi.useFakeTimers();
		const bounds = { x: 816, y: 54, width: 1100, height: 800 };
		let maximized = false;
		let minimized = false;
		const window = Object.assign(new EventEmitter(), {
			getNormalBounds: () => bounds,
			isDestroyed: () => false,
			isFullScreen: () => false,
			isMinimized: () => minimized,
			isMaximized: () => maximized && !minimized,
		});

		rememberMainWindow(window, path, () => undefined);
		maximized = true;
		window.emit("maximize");
		minimized = true;
		window.emit("close");
		expect(readMainWindowState(path)).toEqual({ bounds, maximized: true });
	});
});
