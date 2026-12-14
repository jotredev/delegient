import { useSyncExternalStore } from "react";

const ATTRIBUTES = ["data-theme", "data-style-theme"];

function subscribe(listener: () => void) {
	if (typeof MutationObserver === "undefined") return () => undefined;
	const observer = new MutationObserver(listener);
	observer.observe(document.documentElement, { attributeFilter: ATTRIBUTES, attributes: true });
	return () => observer.disconnect();
}

const snapshot = () => ATTRIBUTES.map((name) => document.documentElement.getAttribute(name) ?? "").join("|");

/** A string that changes whenever the app's colours do (light/dark or the style theme), so charts re-resolve their tokens. */
export function useChartThemeKey(): string {
	return useSyncExternalStore(subscribe, snapshot, () => "");
}
