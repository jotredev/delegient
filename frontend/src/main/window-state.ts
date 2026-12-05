import { readFileSync, renameSync, writeFileSync } from "node:fs";
import type { Rectangle } from "electron";

export const MIN_MAIN_WINDOW_WIDTH = 960;
export const MIN_MAIN_WINDOW_HEIGHT = 640;
const SAVE_DELAY_MS = 300;

type MainWindowState = {
	bounds: Rectangle;
	maximized: boolean;
	zoomLevel?: number;
};

type DisplayGeometry = { bounds: Rectangle; workArea: Rectangle };

type MainWindow = {
	getNormalBounds(): Rectangle;
	isDestroyed(): boolean;
	isFullScreen(): boolean;
	isMaximized(): boolean;
	isMinimized(): boolean;
	on(event: "move" | "resize" | "maximize" | "unmaximize" | "close", listener: () => void): void;
};

function isInteger(value: unknown): value is number {
	return typeof value === "number" && Number.isSafeInteger(value);
}

function isWindowBounds(value: unknown): value is Rectangle {
	if (typeof value !== "object" || value === null) return false;
	const { x, y, width, height } = value as Partial<Rectangle>;
	return isInteger(x) && isInteger(y) && isInteger(width) && width > 0 && isInteger(height) && height > 0;
}

function validZoomLevel(value: unknown): number | undefined {
	return typeof value === "number" && Number.isFinite(value) && value >= -5 && value <= 7 ? value : undefined;
}

export function readMainWindowState(path: string): MainWindowState | undefined {
	let raw: string;
	try {
		raw = readFileSync(path, "utf8");
	} catch (error) {
		if ((error as NodeJS.ErrnoException).code !== "ENOENT") {
			console.warn("Delegient: could not read the main window state:", error);
		}
		return undefined;
	}
	try {
		const state: unknown = JSON.parse(raw);
		if (typeof state !== "object" || state === null) return undefined;
		const { bounds, maximized, zoomLevel } = state as Partial<MainWindowState>;
		if (!isWindowBounds(bounds) || typeof maximized !== "boolean") return undefined;
		const zoom = validZoomLevel(zoomLevel);
		return { bounds, maximized, ...(zoom === undefined ? {} : { zoomLevel: zoom }) };
	} catch {
		return undefined;
	}
}

function containsWindowOrigin(display: Rectangle, window: Rectangle): boolean {
	return window.x >= display.x && window.x < display.x + display.width &&
		window.y >= display.y && window.y < display.y + display.height;
}

export function restoreMainWindowBounds(
	saved: Rectangle,
	primary: DisplayGeometry,
	displays: readonly DisplayGeometry[],
): Rectangle {
	const display = displays.find(({ bounds }) => containsWindowOrigin(bounds, saved));
	const area = (display ?? primary).workArea;
	const width = Math.min(Math.max(saved.width, MIN_MAIN_WINDOW_WIDTH), area.width);
	const height = Math.min(Math.max(saved.height, MIN_MAIN_WINDOW_HEIGHT), area.height);
	if (!display) {
		return { x: area.x + Math.floor((area.width - width) / 2), y: area.y + Math.floor((area.height - height) / 2), width, height };
	}
	return {
		x: Math.max(area.x, Math.min(saved.x, area.x + area.width - width)),
		y: Math.max(area.y, Math.min(saved.y, area.y + area.height - height)),
		width,
		height,
	};
}

/** Save the normal frame and flush pending changes synchronously on window close. */
export function rememberMainWindow(window: MainWindow, path: string, readZoomLevel: () => number | undefined): void {
	let timer: ReturnType<typeof setTimeout> | undefined;
	let maximized = window.isMaximized();
	const rememberMaximized = () => {
		if (!window.isMinimized() && !window.isFullScreen()) maximized = window.isMaximized();
	};
	const save = () => {
		timer = undefined;
		if (window.isDestroyed()) return;
		rememberMaximized();
		const bounds = window.getNormalBounds();
		if (!isWindowBounds(bounds)) return;
		const zoomLevel = validZoomLevel(readZoomLevel());
		const temporary = `${path}.tmp`;
		try {
			writeFileSync(temporary, JSON.stringify({ bounds, maximized, zoomLevel }), { mode: 0o600 });
			renameSync(temporary, path);
		} catch (error) {
			console.warn("Delegient: could not save the main window state:", error);
		}
	};
	const schedule = () => {
		rememberMaximized();
		if (timer !== undefined) clearTimeout(timer);
		timer = setTimeout(save, SAVE_DELAY_MS);
	};
	window.on("move", schedule);
	window.on("resize", schedule);
	window.on("maximize", schedule);
	window.on("unmaximize", schedule);
	window.on("close", () => {
		if (timer !== undefined) clearTimeout(timer);
		save();
	});
}
