import { aoBridge } from "./bridge";

type FocusSource = {
	isFocused?: () => Promise<boolean>;
	onFocused?: (listener: (focused: boolean) => void) => () => void;
};

/**
 * Mirrors document visibility and window focus onto `<html>` as
 * `data-window-hidden` and `data-window-inactive`, so CSS can pause animations
 * while the window is hidden and the continuous decorative ones while it is not
 * focused (see the `data-window-*` rules in styles.css).
 *
 * Focus comes from the native window when the bridge offers it, so clicking
 * into the embedded browser's own view does not mark the app inactive; without
 * it, it follows DOM focus and blur. A hidden window is also inactive.
 * Returns a function that stops listening and clears both attributes.
 */
export function installWindowActivity(doc: Document, win: Window, focusSource: FocusSource | null = aoBridge.window): () => void {
	const root = doc.documentElement;
	const native = typeof focusSource?.onFocused === "function";
	let disposed = false;
	let focused = native ? true : doc.hasFocus();

	const sync = () => {
		const hidden = doc.hidden;
		if (hidden) root.dataset.windowHidden = "true";
		else delete root.dataset.windowHidden;
		if (hidden || !focused) root.dataset.windowInactive = "true";
		else delete root.dataset.windowInactive;
	};
	const setFocused = (next: boolean) => {
		if (disposed) return;
		focused = next;
		sync();
	};
	sync();

	let unsubscribe = () => {};
	if (native && focusSource?.onFocused) {
		unsubscribe = focusSource.onFocused(setFocused);
		void focusSource.isFocused?.().then(setFocused).catch(() => undefined);
	} else {
		const onFocus = () => setFocused(true);
		const onBlur = () => setFocused(false);
		win.addEventListener("focus", onFocus);
		win.addEventListener("blur", onBlur);
		unsubscribe = () => {
			win.removeEventListener("focus", onFocus);
			win.removeEventListener("blur", onBlur);
		};
	}
	doc.addEventListener("visibilitychange", sync);

	return () => {
		disposed = true;
		doc.removeEventListener("visibilitychange", sync);
		unsubscribe();
		delete root.dataset.windowHidden;
		delete root.dataset.windowInactive;
	};
}
