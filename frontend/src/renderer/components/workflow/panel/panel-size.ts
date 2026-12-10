const PANEL_WIDTH = 480;
const PANEL_WIDE = 760;
const PANEL_SHARE = 0.45;
const PANEL_WIDE_SHARE = 0.65;
const BELOW_SHARE = 0.6;
const BELOW_MIN = 280;

/**
 * The room the panel takes. Beside the map it is min(480, 45 % of the pane), or min(760, 65 %) while
 * Cambios or Tiempo is open; below the map (a narrow pane) it takes 60 % of the height. Before the
 * pane is measured it falls back to the fixed widths.
 */
export function panelSize({ pane, beside, wide }: { pane: { width: number; height: number }; beside: boolean; wide: boolean }): { width?: number; height?: number } {
	if (beside) {
		const max = wide ? PANEL_WIDE : PANEL_WIDTH;
		const share = wide ? PANEL_WIDE_SHARE : PANEL_SHARE;
		return { width: pane.width > 0 ? Math.round(Math.min(max, pane.width * share)) : max };
	}
	return { height: pane.height > 0 ? Math.round(Math.max(BELOW_MIN, pane.height * BELOW_SHARE)) : 320 };
}
