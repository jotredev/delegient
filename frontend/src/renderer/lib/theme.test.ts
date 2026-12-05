import { afterEach, describe, expect, it, vi } from "vitest";
import { DEFAULT_THEME_STYLE } from "./theme-palettes";
import {
	applyDocumentTheme,
	applyDocumentThemeStyle,
	isThemeStylePreviewActive,
	previewDocumentThemeStyle,
	readStoredThemePreference,
	readStoredThemeStyle,
	runThemeTransition,
} from "./theme";

describe("runThemeTransition", () => {
	afterEach(() => {
		Reflect.deleteProperty(document, "startViewTransition");
		delete document.documentElement.dataset.theme;
		delete document.documentElement.dataset.styleTheme;
		delete document.documentElement.dataset.themeTransition;
		document.documentElement.style.colorScheme = "";
	});

	it("runs the update immediately when View Transitions are unavailable", () => {
		Reflect.deleteProperty(document, "startViewTransition");
		const update = vi.fn(() => {
			applyDocumentTheme("light");
		});

		runThemeTransition(update);

		expect(update).toHaveBeenCalledOnce();
		expect(document.documentElement.dataset.theme).toBe("light");
		expect(document.documentElement.style.colorScheme).toBe("light");
	});

	it("wraps the update in startViewTransition when available", () => {
		const startViewTransition = vi.fn((callback: () => void) => {
			callback();
			return {
				finished: Promise.resolve(),
				ready: Promise.resolve(),
				updateCallbackDone: Promise.resolve(),
				skipTransition: () => undefined,
			};
		});
		Object.defineProperty(document, "startViewTransition", {
			configurable: true,
			writable: true,
			value: startViewTransition,
		});
		const update = vi.fn(() => {
			applyDocumentThemeStyle("github");
		});

		runThemeTransition(update);

		expect(startViewTransition).toHaveBeenCalledOnce();
		expect(update).toHaveBeenCalledOnce();
		expect(document.documentElement.dataset.styleTheme).toBeUndefined();
		expect(document.documentElement.dataset.themeTransition).toBe("active");
	});

	it("reveals a translucent window's theme in one frame and flips main on reveal", async () => {
		document.documentElement.dataset.windowTranslucent = "true";
		let ready!: () => void;
		const readyPromise = new Promise<void>((resolve) => {
			ready = resolve;
		});
		let callbackDone: Promise<unknown> = Promise.resolve();
		const startViewTransition = vi.fn((callback: () => Promise<void>) => {
			callbackDone = callback();
			return {
				finished: callbackDone.then(() => readyPromise),
				ready: readyPromise,
				updateCallbackDone: callbackDone,
				skipTransition: () => undefined,
			};
		});
		Object.defineProperty(document, "startViewTransition", {
			configurable: true,
			writable: true,
			value: startViewTransition,
		});
		const onReveal = vi.fn();
		try {
			runThemeTransition(() => applyDocumentTheme("light"), onReveal);

			expect(startViewTransition).toHaveBeenCalledOnce();
			expect(document.documentElement.dataset.theme).toBe("light");
			await callbackDone;
			expect(onReveal).not.toHaveBeenCalled();
			ready();
			await readyPromise;
			await Promise.resolve();
			expect(onReveal).toHaveBeenCalledOnce();
		} finally {
			delete document.documentElement.dataset.windowTranslucent;
		}
	});

	it("suppresses per-element transitions while the theme tokens swap", async () => {
		Reflect.deleteProperty(document, "startViewTransition");
		const update = vi.fn(() => {
			applyDocumentTheme("dark");
		});

		runThemeTransition(update);

		expect(document.documentElement.dataset.themeTransition).toBe("active");
		await new Promise((resolve) => requestAnimationFrame(resolve));
		expect(document.documentElement.dataset.themeTransition).toBeUndefined();
	});
});

describe("a single Delegient color theme", () => {
	afterEach(() => {
		window.localStorage.clear();
		delete document.documentElement.dataset.styleTheme;
	});

	it("ignores a stored color style and uses Delegient", () => {
		window.localStorage.setItem("ao.theme-style", "dracula");
		expect(readStoredThemeStyle()).toBe(DEFAULT_THEME_STYLE);
	});

	it("never sets data-style-theme", () => {
		document.documentElement.dataset.styleTheme = "nord";
		applyDocumentThemeStyle("dracula");
		expect(document.documentElement.dataset.styleTheme).toBeUndefined();
	});

	it("does not preview other styles", () => {
		previewDocumentThemeStyle("nord", "orchestrate");
		expect(document.documentElement.dataset.styleTheme).toBeUndefined();
		expect(document.documentElement.dataset.themeTransition).toBeUndefined();
		expect(isThemeStylePreviewActive()).toBe(false);
		previewDocumentThemeStyle(null, "orchestrate");
	});

	it("keeps the theme preference default at system", () => {
		expect(readStoredThemePreference()).toBe("system");
	});

	it("keeps a stored light/dark preference", () => {
		window.localStorage.setItem("ao.theme", "light");
		expect(readStoredThemePreference()).toBe("light");
	});
});
