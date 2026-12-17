import type { BaseWindow, WebContents } from "electron";
import { MAC_TRAFFIC_LIGHT_ROW_HEIGHT, MAC_WINDOW_BUTTON_RADIUS, MAC_WINDOW_BUTTON_X } from "../shared/window-chrome";

/**
 * Native buttons use points, while the shell header scales with Chromium zoom.
 * `edgeExtra` is the extra edge spacing Interface v2 adds (0 when it is off).
 */
export function syncMacWindowButtons(
	window: Pick<BaseWindow, "isDestroyed" | "isFullScreen" | "setWindowButtonPosition" | "getWindowButtonPosition">,
	shell: Pick<WebContents, "isDestroyed" | "getZoomFactor">,
	edgeExtra = 0,
): void {
	if (window.isDestroyed() || shell.isDestroyed()) return;
	if (window.isFullScreen()) return;
	const x = MAC_WINDOW_BUTTON_X + edgeExtra;
	const y = Math.max(0, Math.round(MAC_TRAFFIC_LIGHT_ROW_HEIGHT * shell.getZoomFactor() / 2 - MAC_WINDOW_BUTTON_RADIUS));
	const current = window.getWindowButtonPosition();
	if (current?.x === x && current.y === y) return;
	window.setWindowButtonPosition({ x, y });
}

/**
 * Sends `window:zoom` to the shell only when the factor differs from the last
 * one sent, unless forced (show, restore, reload).
 */
export function createZoomSender(
	shell: Pick<WebContents, "isDestroyed" | "getZoomFactor" | "send">,
): (force: boolean) => void {
	let lastSent: number | null = null;
	return (force) => {
		if (shell.isDestroyed()) return;
		const zoom = shell.getZoomFactor();
		if (!force && zoom === lastSent) return;
		lastSent = zoom;
		shell.send("window:zoom", zoom);
	};
}

/**
 * Debounces the native chrome sync that follows window resizes. A drag fires
 * `resize` per frame, so `schedule` waits for the drag to pause; `flush` runs
 * the sync now (the resize settled); `cancel` drops a pending one (window closed).
 */
export function createResizeChromeSync(
	sync: (force: boolean) => void,
	delayMs = 120,
): { schedule: () => void; flush: () => void; cancel: () => void } {
	let timer: ReturnType<typeof setTimeout> | null = null;
	const cancel = () => {
		if (timer) clearTimeout(timer);
		timer = null;
	};
	return {
		schedule: () => {
			cancel();
			timer = setTimeout(() => {
				timer = null;
				sync(false);
			}, delayMs);
		},
		flush: () => {
			cancel();
			sync(false);
		},
		cancel,
	};
}
