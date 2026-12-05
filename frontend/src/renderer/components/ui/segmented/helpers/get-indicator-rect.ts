/**
 * Turns the measures of a selector option into the position and size the highlighted
 * background must take, so the background can slide to exactly cover that option. With
 * `both` (a grid of several rows) it also gives the vertical position and the height.
 */
export function getIndicatorRect(
	item: { offsetLeft: number; offsetWidth: number; offsetTop?: number; offsetHeight?: number },
	axis: "x" | "both" = "x",
): { x: number; width: number } | { x: number; y: number; width: number; height: number } {
	if (axis === "both") {
		return {
			x: item.offsetLeft,
			y: item.offsetTop ?? 0,
			width: item.offsetWidth,
			height: item.offsetHeight ?? 0,
		};
	}
	return { x: item.offsetLeft, width: item.offsetWidth };
}
