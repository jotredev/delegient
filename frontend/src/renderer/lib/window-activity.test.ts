import { readFileSync } from "node:fs";
import path from "node:path";
import { afterEach, describe, expect, it, vi } from "vitest";
import { aoBridge } from "./bridge";
import { installWindowActivity } from "./window-activity";

function setHidden(value: boolean) {
	Object.defineProperty(document, "hidden", { configurable: true, get: () => value });
	document.dispatchEvent(new Event("visibilitychange"));
}

describe("installWindowActivity", () => {
	let dispose: (() => void) | undefined;
	afterEach(() => {
		dispose?.();
		dispose = undefined;
		setHidden(false);
	});

	const root = document.documentElement;

	it("marks the page hidden, and inactive with it, then clears both on show", () => {
		dispose = installWindowActivity(document, window, null);
		expect(root.dataset.windowHidden).toBeUndefined();
		setHidden(true);
		expect(root.dataset.windowHidden).toBe("true");
		expect(root.dataset.windowInactive).toBe("true");
		setHidden(false);
		expect(root.dataset.windowHidden).toBeUndefined();
	});

	it("marks the page inactive on blur and clears it on focus without marking it hidden", () => {
		vi.spyOn(document, "hasFocus").mockReturnValue(true);
		dispose = installWindowActivity(document, window, null);
		window.dispatchEvent(new Event("blur"));
		expect(root.dataset.windowInactive).toBe("true");
		expect(root.dataset.windowHidden).toBeUndefined();
		window.dispatchEvent(new Event("focus"));
		expect(root.dataset.windowInactive).toBeUndefined();
	});

	it("follows the native window focus when the bridge provides it, ignoring DOM blur", async () => {
		let push: (focused: boolean) => void = () => undefined;
		const off = vi.fn();
		dispose = installWindowActivity(document, window, {
			isFocused: async () => true,
			onFocused: (listener) => {
				push = listener;
				return off;
			},
		});
		window.dispatchEvent(new Event("blur"));
		expect(root.dataset.windowInactive).toBeUndefined();
		push(false);
		expect(root.dataset.windowInactive).toBe("true");
		push(true);
		expect(root.dataset.windowInactive).toBeUndefined();
		dispose();
		dispose = undefined;
		expect(off).toHaveBeenCalled();
	});

	it("keeps the web fallback bridge active even when the page reports no focus", async () => {
		vi.spyOn(document, "hasFocus").mockReturnValue(false);
		dispose = installWindowActivity(document, window, aoBridge.window);
		await Promise.resolve();
		window.dispatchEvent(new Event("blur"));
		expect(root.dataset.windowInactive).toBeUndefined();
	});

	it("removes both attributes when disposed", () => {
		const stop = installWindowActivity(document, window, null);
		setHidden(true);
		stop();
		expect(root.dataset.windowHidden).toBeUndefined();
		expect(root.dataset.windowInactive).toBeUndefined();
	});
});

describe("window activity stylesheet", () => {
	const css = readFileSync(path.resolve(__dirname, "../styles.css"), "utf8");

	it("pauses every animation while hidden", () => {
		expect(css).toContain('html[data-window-hidden="true"] *::after');
		expect(css).toMatch(/html\[data-window-hidden="true"\] \*,[^{]*\{\s*animation-play-state: paused !important;/);
	});

	it.each([
		".chat-working-shimmer",
		".chat-working-sweep",
		".sidebar-working-shimmer",
		".chat-lattice-dot[data-trail-step]",
		".animate-spin",
		".animate-pulse",
		".animate-status-pulse",
		".animate-attention-card-pulse::before",
		".link-favicon-shimmer",
		".ultra-text",
	])("pauses %s while unfocused", (selector) => {
		const block = css.slice(css.indexOf('html[data-window-inactive="true"] :is('));
		expect(block.slice(0, block.indexOf("}"))).toContain(selector);
	});
});
