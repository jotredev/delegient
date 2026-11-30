// The Delegient mark: the robot conductor from the app icon, drawn as a
// one-colour silhouette (helmet with visor and eyes, hand raising a baton).
// It follows the text colour (currentColor), so it reads in light and dark
// themes. Same shape as the menu bar icon (assets/trayIconTemplate*.png) and
// the standalone copy in assets/ao-logo.svg.
export function DelegientLogo({ className }: { className?: string }) {
	return (
		<svg
			className={`inline-block shrink-0 text-foreground ${className ?? ""}`}
			viewBox="0 0 20 20"
			fill="currentColor"
			aria-hidden="true"
			focusable="false"
		>
			<path
				fillRule="evenodd"
				d="M5 11a6.5 6 0 1 0 13 0a6.5 6 0 1 0 -13 0Z M9.2 7.9h4.4a2.6 2.6 0 0 1 2.6 2.6v1a2.6 2.6 0 0 1 -2.6 2.6h-4.4a2.6 2.6 0 0 1 -2.6 -2.6v-1a2.6 2.6 0 0 1 2.6 -2.6Z"
			/>
			<rect x="16.6" y="8.8" width="2.4" height="4.4" rx="1" />
			<circle cx="9.65" cy="10.95" r="1.25" />
			<circle cx="13.15" cy="10.95" r="1.25" />
			<circle cx="2" cy="10.8" r="1.4" />
			<path d="M2 10.8L5.4 0.8" stroke="currentColor" strokeWidth="1.3" strokeLinecap="round" fill="none" />
		</svg>
	);
}
