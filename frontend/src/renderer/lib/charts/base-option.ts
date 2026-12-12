import { resolveCssColor } from "./resolve-css-color";

/** The concrete colours and font every chart shares, read from the app's tokens (so light and dark both work). */
export type ChartTheme = {
	text: string;
	muted: string;
	grid: string;
	tooltipBackground: string;
	tooltipText: string;
	fontFamily: string;
};

/** Reads the shared chart colours now. Call it again after a theme change. */
export function readChartTheme(resolve: (value: string) => string = (value) => resolveCssColor(value)): ChartTheme {
	return {
		fontFamily: typeof document === "undefined" ? "sans-serif" : getComputedStyle(document.body).fontFamily || "sans-serif",
		grid: resolve("var(--color-border)"),
		muted: resolve("var(--color-muted-foreground)"),
		text: resolve("var(--color-foreground)"),
		tooltipBackground: resolve("var(--color-foreground)"),
		tooltipText: resolve("var(--color-background)"),
	};
}

export function escapeHtml(value: string): string {
	return value.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");
}

/** Options every chart starts from: no animation (DESIGN: a chart needs none) and the app font. */
export function baseOption(theme: ChartTheme) {
	return { animation: false as const, textStyle: { fontFamily: theme.fontFamily } };
}

/** The flat inverted tooltip: foreground as background, background as text, no shadow, 6 px radius. */
export function tooltipOption(theme: ChartTheme) {
	return {
		backgroundColor: theme.tooltipBackground,
		borderWidth: 0,
		extraCssText: "box-shadow:none;border-radius:6px",
		padding: [6, 10] as [number, number],
		textStyle: { color: theme.tooltipText, fontSize: 12 },
		// Keep the tooltip inside the chart's box so the panel never gets a horizontal scrollbar.
		confine: true,
	};
}
