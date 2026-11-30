// The Delegient mark (the robot conductor) as markup for react-native-svg's
// SvgXml. Same geometry as frontend/src/renderer/components/DelegientLogo.tsx
// (20 x 20 grid); delegientArt.source.test.ts fails if the two drift apart.
// Drawn here on a 1000-unit grid (the logo scaled by 50) so the update screen's
// pose constants read like pixels. Unlike the desktop logo, which follows the
// text colour, the helmet has a fixed light fill and a dark visor so it reads on
// any background.
//
// Split in two so the update screen can move the baton on its own: the baton
// sits behind the body, as in the app icon.

export const DELEGIENT_SCALE = 50;
const HELMET = "#E9ECF1";
const VISOR = "#111213";
const CYAN = "#3fd8f2";
const AMBER = "#ffb02e";
const MAGENTA = "#ff4fb3";

/** The helmet outline (evenodd, visor hole cut out), on the logo's 20-unit grid. */
export const DELEGIENT_OUTLINE =
	"M5 11a6.5 6 0 1 0 13 0a6.5 6 0 1 0 -13 0Z M9.2 7.9h4.4a2.6 2.6 0 0 1 2.6 2.6v1a2.6 2.6 0 0 1 -2.6 2.6h-4.4a2.6 2.6 0 0 1 -2.6 -2.6v-1a2.6 2.6 0 0 1 2.6 -2.6Z";

const SCALE = `transform="scale(${DELEGIENT_SCALE})"`;

/** The baton: an amber stick from the raised hand. */
export const DELEGIENT_BATON = `<g ${SCALE}><path d="M2 10.8L5.4 0.8" stroke="${AMBER}" stroke-width="1.3" stroke-linecap="round" fill="none"/></g>`;

/** Helmet, visor, eyes, earpiece, hand and the three agent dots. */
export const DELEGIENT_BODY =
	`<g ${SCALE}>` +
	`<path fill-rule="evenodd" fill="${HELMET}" d="${DELEGIENT_OUTLINE}"/>` +
	`<rect x="6.6" y="7.9" width="9.6" height="5.2" rx="2.6" fill="${VISOR}"/>` +
	`<rect x="16.6" y="8.8" width="2.4" height="4.4" rx="1" fill="${MAGENTA}"/>` +
	`<circle cx="9.65" cy="10.95" r="1.25" fill="${CYAN}"/>` +
	`<circle cx="13.15" cy="10.95" r="1.25" fill="${CYAN}"/>` +
	`<circle cx="2" cy="10.8" r="1.4" fill="${HELMET}"/>` +
	`<circle cx="7.6" cy="18.6" r="1.1" fill="${CYAN}"/>` +
	`<circle cx="11.5" cy="18.9" r="1.1" fill="${AMBER}"/>` +
	`<circle cx="15.4" cy="18.6" r="1.1" fill="${MAGENTA}"/>` +
	`</g>`;
