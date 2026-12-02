import { useCallback, useEffect, useState } from "react";
import { aoBridge } from "../lib/bridge";

/** The window's page zoom as a whole percent (110 for 1.095), read from Electron's webFrame. */
function readZoomPercent(): number {
	const factor = aoBridge.app.getZoomFactor?.() ?? 1;
	return Math.round((Number.isFinite(factor) && factor > 0 ? factor : 1) * 100);
}

/**
 * The app's page zoom and a reset to 100%. Zooming resizes the CSS viewport, so the
 * window's resize event is the change signal; it is re-read on every resize and the
 * state only moves when the percent does.
 */
export function useAppZoom(): { percent: number; reset: () => void } {
	const [percent, setPercent] = useState(readZoomPercent);
	useEffect(() => {
		const update = () => setPercent(readZoomPercent());
		window.addEventListener("resize", update);
		return () => window.removeEventListener("resize", update);
	}, []);
	const reset = useCallback(() => {
		aoBridge.app.resetZoom?.();
		// setZoomLevel resizes the viewport too, but read now so the UI does not wait a frame.
		setPercent(readZoomPercent());
	}, []);
	return { percent, reset };
}
