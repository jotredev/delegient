import { SEGMENTED_COLLAPSED_WIDTH, SEGMENTED_PADDING } from "../constants";

/**
 * Calculates the width of every option in a selector that reveals the name of the chosen one:
 * the others stay collapsed and the chosen one takes the free space (never less than the
 * collapsed width), so the options always fill the container.
 */
export function getRevealWidths(
	containerWidth: number,
	itemCount: number,
	activeIndex: number,
	options: { padding?: number; collapsedWidth?: number } = {},
): number[] {
	const { padding = SEGMENTED_PADDING, collapsedWidth = SEGMENTED_COLLAPSED_WIDTH } = options;
	if (!Number.isInteger(activeIndex) || activeIndex < 0 || activeIndex >= itemCount) {
		throw new RangeError(`activeIndex ${activeIndex} is outside [0, ${itemCount})`);
	}
	const activeWidth = Math.max(collapsedWidth, containerWidth - 2 * padding - collapsedWidth * (itemCount - 1));
	return Array.from({ length: itemCount }, (_, index) => (index === activeIndex ? activeWidth : collapsedWidth));
}
