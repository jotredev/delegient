// Width in px of an option that is not selected: just enough to show its icon.
export const SEGMENTED_COLLAPSED_WIDTH = 40;

// Padding in px between the selector's background and its options, on every side.
export const SEGMENTED_PADDING = 4;

// Cubic-bezier curves of the easings the mockups name: power3.out, power2.out and back.out(2).
type Bezier = [number, number, number, number];

// Animation values of the selector, taken from the mockups; the icon wrapper is animated, never the svg.
export const SEGMENTED_MOTION: {
	indicator: { duration: number; ease: Bezier };
	fade: { duration: number; ease: Bezier };
	label: { duration: number; delay: number; ease: Bezier };
	icon: { duration: number; ease: Bezier; from: { rotate: number; scale: number } };
} = {
	indicator: { duration: 0.45, ease: [0.215, 0.61, 0.355, 1] },
	fade: { duration: 0.2, ease: [0.25, 0.46, 0.45, 0.94] },
	label: { duration: 0.35, delay: 0.08, ease: [0.25, 0.46, 0.45, 0.94] },
	icon: { duration: 0.5, ease: [0.34, 1.56, 0.64, 1], from: { rotate: -60, scale: 0.7 } },
};
