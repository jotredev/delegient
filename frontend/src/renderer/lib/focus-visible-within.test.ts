import { afterEach, describe, expect, it, vi } from "vitest";
import { FOCUS_VISIBLE_WITHIN, installFocusVisibleWithin } from "./focus-visible-within";

function build() {
	document.body.innerHTML = `<div id="row"><div id="actions"><button id="action">x</button></div></div><button id="other">y</button>`;
	return {
		row: document.getElementById("row")!,
		actions: document.getElementById("actions")!,
		action: document.getElementById("action") as HTMLButtonElement,
		other: document.getElementById("other") as HTMLButtonElement,
	};
}

/** jsdom has no notion of keyboard vs pointer focus, so decide :focus-visible here. */
function focusVisible(visible: boolean) {
	const matches = Element.prototype.matches;
	return vi.spyOn(Element.prototype, "matches").mockImplementation(function (this: Element, selector: string) {
		if (selector === ":focus-visible") return visible && this === document.activeElement;
		return matches.call(this, selector);
	});
}

let dispose: (() => void) | undefined;

function install() {
	dispose = installFocusVisibleWithin(document);
}

afterEach(() => {
	dispose?.();
	dispose = undefined;
	vi.restoreAllMocks();
	vi.useRealTimers();
	document.body.innerHTML = "";
});

describe("focus-visible-within", () => {
	it("marks every ancestor of the keyboard-focused element below <body>", () => {
		const { row, actions, action } = build();
		focusVisible(true);
		install();
		action.focus();
		expect(row.hasAttribute(FOCUS_VISIBLE_WITHIN)).toBe(true);
		expect(actions.hasAttribute(FOCUS_VISIBLE_WITHIN)).toBe(true);
		expect(action.hasAttribute(FOCUS_VISIBLE_WITHIN)).toBe(false);
		expect(document.body.hasAttribute(FOCUS_VISIBLE_WITHIN)).toBe(false);
	});

	it("marks nothing for pointer focus", () => {
		const { row, action } = build();
		focusVisible(false);
		install();
		action.focus();
		expect(row.hasAttribute(FOCUS_VISIBLE_WITHIN)).toBe(false);
	});

	it("marks an element already focused when installed", () => {
		const { row, action } = build();
		focusVisible(true);
		action.focus();
		install();
		expect(row.hasAttribute(FOCUS_VISIBLE_WITHIN)).toBe(true);
	});

	it("moves the marks when focus moves and clears them when it leaves", async () => {
		const { row, action, other } = build();
		focusVisible(true);
		install();
		action.focus();
		other.focus();
		expect(row.hasAttribute(FOCUS_VISIBLE_WITHIN)).toBe(false);
		action.focus();
		expect(row.hasAttribute(FOCUS_VISIBLE_WITHIN)).toBe(true);
		action.blur();
		await Promise.resolve();
		expect(document.querySelectorAll(`[${FOCUS_VISIBLE_WITHIN}]`)).toHaveLength(0);
	});

	it("lets go of the old ancestors when the focused element is removed", () => {
		vi.useFakeTimers();
		const { row, actions, action } = build();
		focusVisible(true);
		install();
		action.focus();
		actions.remove();
		vi.advanceTimersByTime(250);
		expect(row.hasAttribute(FOCUS_VISIBLE_WITHIN)).toBe(false);
	});

	it("removes its listeners and marks when disposed", () => {
		const { row, action } = build();
		focusVisible(true);
		install();
		action.focus();
		dispose!();
		dispose = undefined;
		expect(row.hasAttribute(FOCUS_VISIBLE_WITHIN)).toBe(false);
		action.blur();
		action.focus();
		expect(row.hasAttribute(FOCUS_VISIBLE_WITHIN)).toBe(false);
	});

	it("marks a wrapper inserted around a middle ancestor on the next sync", () => {
		vi.useFakeTimers();
		const { row, actions, action } = build();
		focusVisible(true);
		install();
		action.focus();
		// Re-parenting makes jsdom drop focus, so pin it: only the ancestor chain changes.
		vi.spyOn(document, "activeElement", "get").mockReturnValue(action);
		const wrapper = document.createElement("section");
		row.insertBefore(wrapper, actions);
		wrapper.append(actions);
		vi.advanceTimersByTime(250);
		expect(wrapper.hasAttribute(FOCUS_VISIBLE_WITHIN)).toBe(true);
		expect(actions.hasAttribute(FOCUS_VISIBLE_WITHIN)).toBe(true);
		expect(row.hasAttribute(FOCUS_VISIBLE_WITHIN)).toBe(true);
	});
});
