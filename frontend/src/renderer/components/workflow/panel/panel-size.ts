import type { PanelLayout } from "./PanelFrame";

const PANEL_WIDTH = 640;
const PANEL_SHARE = 0.55;
const BELOW_SHARE = 0.6;
const BELOW_MIN = 280;

/**
 * The room the panel takes. Beside the map it is min(640, 55 % of the pane) for every panel and
 * every tab, so switching tabs never resizes it; below the map (a narrow pane) it takes 60 % of the
 * height; as a sheet (a very narrow pane) it covers the whole pane, so it has no size of its own.
 * Before the pane is measured it falls back to the fixed width.
 */
export function panelSize({ pane, layout }: { pane: { width: number; height: number }; layout: PanelLayout }): { width?: number; height?: number } {
	if (layout === "sheet") return {};
	if (layout === "beside") return { width: pane.width > 0 ? Math.round(Math.min(PANEL_WIDTH, pane.width * PANEL_SHARE)) : PANEL_WIDTH };
	return { height: pane.height > 0 ? Math.round(Math.max(BELOW_MIN, pane.height * BELOW_SHARE)) : 320 };
}
