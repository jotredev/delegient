import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { useAppZoom } from "../hooks/useAppZoom";
import { Button } from "./ui/button";

const VISIBLE_MS = 2000;

/**
 * Says the window's zoom when it changes (Cmd+= / Cmd+- / Cmd+0), as Chrome does: a small
 * floating pill at the top right with the percent and, away from 100%, a Reset. It hides
 * on its own, and stays while the pointer is on it.
 */
export function ZoomIndicator() {
	const { t } = useTranslation();
	const { percent, reset } = useAppZoom();
	const reduceMotion = useReducedMotion();
	const [visible, setVisible] = useState(false);
	const [hovered, setHovered] = useState(false);
	const shown = useRef(percent);
	useEffect(() => {
		if (shown.current === percent) return;
		shown.current = percent;
		setVisible(true);
	}, [percent]);
	useEffect(() => {
		if (!visible || hovered) return;
		const timer = window.setTimeout(() => setVisible(false), VISIBLE_MS);
		return () => window.clearTimeout(timer);
	}, [visible, hovered, percent]);
	return (
		<AnimatePresence>
			{visible ? (
				<motion.div
					key="zoom-indicator"
					role="status"
					aria-live="polite"
					data-testid="zoom-indicator"
					className="fixed top-14 right-4 z-overlay flex h-11 items-center gap-2 rounded-(--radius-row) bg-(--flyout) ps-4 pe-1.5 text-sm text-foreground shadow-(--shadow-flyout) [-webkit-app-region:no-drag]"
					initial={reduceMotion ? false : { opacity: 0, y: -6, scale: 0.97 }}
					animate={{ opacity: 1, y: 0, scale: 1 }}
					exit={reduceMotion ? { opacity: 0, transition: { duration: 0 } } : { opacity: 0, y: -6, scale: 0.97 }}
					transition={{ duration: 0.18, ease: [0.16, 1, 0.3, 1] }}
					onPointerEnter={() => setHovered(true)}
					onPointerLeave={() => setHovered(false)}
				>
					<span className="tabular-nums">{t("zoom.percent", { value: percent })}</span>
					{percent !== 100 ? (
						<Button type="button" size="sm" variant="quiet" onClick={reset}>
							{t("zoom.reset")}
						</Button>
					) : (
						<span className="w-1.5" />
					)}
				</motion.div>
			) : null}
		</AnimatePresence>
	);
}
