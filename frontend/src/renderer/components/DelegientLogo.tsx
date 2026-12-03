// The Delegient mark: the robot conductor from the app icon (helmet with
// visor, hand raising a baton) with the team colours of its three agents:
// cyan eyes, amber baton, magenta earpiece and three agent dots below. The
// helmet follows the text colour (currentColor), so it reads in light and dark
// themes. Same shape as the menu bar icon (assets/trayIconTemplate*.png, which
// macOS draws in one colour) and the standalone copy in assets/ao-logo.svg.
const CYAN = "#3fd8f2";
const AMBER = "#ffb02e";
const MAGENTA = "#ff4fb3";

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
				data-logo-part="helmet"
				fillRule="evenodd"
				d="M5 11a6.5 6 0 1 0 13 0a6.5 6 0 1 0 -13 0Z M9.2 7.9h4.4a2.6 2.6 0 0 1 2.6 2.6v1a2.6 2.6 0 0 1 -2.6 2.6h-4.4a2.6 2.6 0 0 1 -2.6 -2.6v-1a2.6 2.6 0 0 1 2.6 -2.6Z"
			/>
			<rect data-logo-part="helmet" x="16.6" y="8.8" width="2.4" height="4.4" rx="1" fill={MAGENTA} />
			<circle data-logo-part="visor" cx="9.65" cy="10.95" r="1.25" fill={CYAN} />
			<circle data-logo-part="visor" cx="13.15" cy="10.95" r="1.25" fill={CYAN} />
			<circle data-logo-part="baton" cx="2" cy="10.8" r="1.4" />
			<path data-logo-part="baton" d="M2 10.8L5.4 0.8" stroke={AMBER} strokeWidth="1.3" strokeLinecap="round" fill="none" />
			<circle data-logo-part="team" cx="7.6" cy="18.6" r="1.1" fill={CYAN} />
			<circle data-logo-part="team" cx="11.5" cy="18.9" r="1.1" fill={AMBER} />
			<circle data-logo-part="team" cx="15.4" cy="18.6" r="1.1" fill={MAGENTA} />
		</svg>
	);
}
