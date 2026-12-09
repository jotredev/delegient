import type { Size } from "./workflow-layout";

export type FitLimits = { minZoom: number; maxZoom: number; padding?: number };
export type FitViewport = { x: number; y: number; zoom: number };

/**
 * The viewport that shows the whole map when it can, never below the readable minimum zoom.
 * On each axis a map that fits is centred; one that does not is anchored to the start (top,
 * left) so the first card is fully visible and the person pans to the rest.
 */
export function computeFitViewport(bounds: Size, container: Size, { minZoom, maxZoom, padding = 0 }: FitLimits): FitViewport {
	const availW = Math.max(container.width - 2 * padding, 1);
	const availH = Math.max(container.height - 2 * padding, 1);
	const fit = Math.min(availW / bounds.width, availH / bounds.height);
	const zoom = Math.min(maxZoom, Math.max(minZoom, fit));
	const w = bounds.width * zoom;
	const h = bounds.height * zoom;
	return {
		x: w <= availW ? padding + (availW - w) / 2 : padding,
		y: h <= availH ? padding + (availH - h) / 2 : padding,
		zoom,
	};
}
