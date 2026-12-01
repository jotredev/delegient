/**
 * Hover state an option must keep: it is dropped as soon as the option can no longer show a
 * tooltip, because Radix does not report the close it did not cause itself.
 */
export function nextTooltipHovered(hovered: boolean, showTooltip: boolean): boolean {
	return showTooltip ? hovered : false;
}
