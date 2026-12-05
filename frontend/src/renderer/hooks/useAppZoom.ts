import { useCallback, useEffect, useState } from "react";
import { aoBridge } from "../lib/bridge";

/** Zoom bounds, matching the preload's level clamp (-3 and 4.5 levels of 1.2x). */
export const ZOOM_MIN_PERCENT = 58;
export const ZOOM_MAX_PERCENT = 227;

/** The window's page zoom as a whole percent (110 for 1.095), read from Electron's webFrame. */
function readZoomPercent(): number {
	const factor = aoBridge.app.getZoomFactor?.() ?? 1;
	return Math.round((Number.isFinite(factor) && factor > 0 ? factor : 1) * 100);
}

/**
 * The app's page zoom, a step in or out and a reset to 100%. Zooming resizes the CSS
 * viewport, so the window's resize event is the change signal; it is re-read on every
 * resize and the state only moves when the percent does.
 */
export function useAppZoom(): {
	percent: number;
	reset: () => void;
	zoomIn: () => void;
	zoomOut: () => void;
	canZoomIn: boolean;
	canZoomOut: boolean;
} {
	const [percent, setPercent] = useState(readZoomPercent);
	useEffect(() => {
		const update = () => setPercent(readZoomPercent());
		window.addEventListener("resize", update);
		return () => window.removeEventListener("resize", update);
	}, []);
	// Each change resizes the viewport too, but read now so the UI does not wait a frame.
	const reset = useCallback(() => {
		aoBridge.app.resetZoom?.();
		setPercent(readZoomPercent());
	}, []);
	const zoomIn = useCallback(() => {
		aoBridge.app.zoomBy?.(1);
		setPercent(readZoomPercent());
	}, []);
	const zoomOut = useCallback(() => {
		aoBridge.app.zoomBy?.(-1);
		setPercent(readZoomPercent());
	}, []);
	return { percent, reset, zoomIn, zoomOut, canZoomIn: percent < ZOOM_MAX_PERCENT, canZoomOut: percent > ZOOM_MIN_PERCENT };
}
