import { useSyncExternalStore } from "react";

/**
 * One shared one-second clock for every live duration in the workflow panels: a single interval
 * serves all subscribers, stops when the last one leaves and does not tick while the window is hidden.
 */
const listeners = new Set<() => void>();
let timer: ReturnType<typeof setInterval> | null = null;
let snapshot = Date.now();

function tick() {
	if (typeof document !== "undefined" && document.hidden) return;
	snapshot = Date.now();
	for (const listener of listeners) listener();
}

export function subscribeLiveClock(listener: () => void): () => void {
	if (listeners.size === 0) {
		snapshot = Date.now();
		timer = setInterval(tick, 1000);
		if (typeof document !== "undefined") document.addEventListener("visibilitychange", tick);
	}
	listeners.add(listener);
	return () => {
		listeners.delete(listener);
		if (listeners.size === 0 && timer !== null) {
			clearInterval(timer);
			timer = null;
			if (typeof document !== "undefined") document.removeEventListener("visibilitychange", tick);
		}
	};
}

const getSnapshot = () => snapshot;

/** The current time in milliseconds, refreshed once a second while the component is mounted. */
export function useLiveNow(): number {
	return useSyncExternalStore(subscribeLiveClock, getSnapshot, getSnapshot);
}
