// The Delegient mark (a woven "D"): static inline SVG that follows the text
// colour (currentColor) and uses the app background for the halos at the
// crossings, so it reads in both light and dark themes. Source of truth for
// the shape: assets/ao-logo.svg (standalone copy used outside the renderer).
export function DelegientLogo({ className }: { className?: string }) {
	return (
		<svg
			className={`inline-block shrink-0 text-foreground ${className ?? ""}`}
			viewBox="0 0 96 96"
			fill="currentColor"
			aria-hidden="true"
			focusable="false"
		>
			<rect x="18" y="14" width="48" height="14" rx="7" />
			<rect x="18" y="68" width="48" height="14" rx="7" />
			<path d="M77.21 23.43A30 30 0 0 1 88.53 38.73A6 6 0 0 1 77.12 42.44A18 18 0 0 0 70.32 33.26A6 6 0 0 1 77.21 23.43Z" />
			<path d="M77.21 72.57A30 30 0 0 0 88.53 57.27A6 6 0 0 0 77.12 53.56A18 18 0 0 1 70.32 62.74A6 6 0 0 0 77.21 72.57Z" />
			<rect x="26" y="14" width="12" height="68" rx="6" stroke="var(--background)" strokeWidth="4" paintOrder="stroke" />
			<rect x="18" y="41" width="62" height="14" rx="7" stroke="var(--background)" strokeWidth="4" paintOrder="stroke" />
		</svg>
	);
}
