/**
 * Puts `data-focus-visible-within` on every ancestor of the element that has
 * keyboard focus (`:focus-visible`), up to but not including <body>.
 *
 * CSS then writes "a control inside X has keyboard focus" as
 * `X[data-focus-visible-within] …` instead of `X:has(:focus-visible) …`. The
 * two match the same elements: only the focused element can match
 * `:focus-visible`, so X has a focus-visible descendant exactly when it is an
 * ancestor of that element. The `:has()` form made Chromium re-check every
 * sidebar row and group on each DOM change anywhere in the app. This runs only
 * when focus moves.
 */

export const FOCUS_VISIBLE_WITHIN = "data-focus-visible-within";

function keyboardFocused(doc: Document): Element | null {
	const active = doc.activeElement;
	if (!active || !active.isConnected || active === doc.body || active === doc.documentElement) return null;
	try {
		return active.matches(":focus-visible") ? active : null;
	} catch {
		return null;
	}
}

function sameChain(from: Element, marked: Element[], root: Document): boolean {
	let index = 0;
	for (let element = from.parentElement; element && element !== root.body && element !== root.documentElement; element = element.parentElement) {
		if (marked[index++] !== element) return false;
	}
	return index === marked.length;
}

/** Starts keeping the attribute in step with focus in `root`; the returned function stops and clears it. */
export function installFocusVisibleWithin(root: Document = document): () => void {
	let focused: Element | null = null;
	let marked: Element[] = [];
	let watch: ReturnType<typeof setInterval> | undefined;

	const clear = () => {
		for (const element of marked) element.removeAttribute(FOCUS_VISIBLE_WITHIN);
		marked = [];
		focused = null;
		if (watch !== undefined) {
			clearInterval(watch);
			watch = undefined;
		}
	};

	const sync = () => {
		const next = keyboardFocused(root);
		// Same element under the same chain of ancestors: nothing to change.
		if (next && next === focused && sameChain(next, marked, root)) return;
		clear();
		if (!next) return;
		focused = next;
		for (let element = next.parentElement; element && element !== root.body && element !== root.documentElement; element = element.parentElement) {
			element.setAttribute(FOCUS_VISIBLE_WITHIN, "");
			marked.push(element);
		}
		// A focused element that is removed or moved fires no focus event, but
		// :has() would let go of its old ancestors at once. Check while one is marked.
		watch = setInterval(sync, 200);
	};

	const onFocusOut = () => queueMicrotask(sync);
	root.addEventListener("focusin", sync, true);
	// Focus leaving to nothing fires only focusout, and activeElement settles after it.
	root.addEventListener("focusout", onFocusOut, true);
	// A key press can turn a pointer-focused control focus-visible without moving focus.
	root.addEventListener("keydown", sync, true);
	sync();

	return () => {
		root.removeEventListener("focusin", sync, true);
		root.removeEventListener("focusout", onFocusOut, true);
		root.removeEventListener("keydown", sync, true);
		clear();
	};
}
