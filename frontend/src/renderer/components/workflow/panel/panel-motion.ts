import type { Easing } from "motion/react";

/** The workflow panel's motion (DESIGN.md, "Paneles del flujo de trabajo"). Every value is instant under reduced motion. */
export const PANEL_MOTION = {
	/** The slot slides in from this far (px) while it fades in; it leaves the same way. */
	slidePx: 24,
	enter: { duration: 0.28, ease: [0.215, 0.61, 0.355, 1] as Easing },
	exit: { duration: 0.2, ease: "easeIn" as Easing },
	/** Widening for Cambios and Tiempo: the new strip is revealed leftwards. */
	widen: { duration: 0.28, ease: "easeInOut" as Easing },
	/** The mockup's content entrance: the blocks rise 8 px and fade in, 30 ms apart. */
	content: { riseDy: 8, duration: 0.28, stagger: 0.03, ease: [0.215, 0.61, 0.355, 1] as Easing },
};
