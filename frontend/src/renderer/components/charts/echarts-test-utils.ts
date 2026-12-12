import { vi } from "vitest";

/** A fake ECharts instance that records what the hook did to it. */
export type FakeChart = {
	setOption: ReturnType<typeof vi.fn>;
	resize: ReturnType<typeof vi.fn>;
	dispose: ReturnType<typeof vi.fn>;
	on: ReturnType<typeof vi.fn>;
	handlers: Record<string, (params: unknown) => void>;
};

export function createFakeChart(): FakeChart {
	const handlers: FakeChart["handlers"] = {};
	return {
		dispose: vi.fn(),
		handlers,
		on: vi.fn((name: string, handler: (params: unknown) => void) => {
			handlers[name] = handler;
		}),
		resize: vi.fn(),
		setOption: vi.fn(),
	};
}

/** Gives every element a non-zero size, as a laid-out browser would (jsdom reports 0). */
export function giveElementsSize(width = 400, height = 200) {
	const original = { height: Object.getOwnPropertyDescriptor(HTMLElement.prototype, "clientHeight"), width: Object.getOwnPropertyDescriptor(HTMLElement.prototype, "clientWidth") };
	Object.defineProperty(HTMLElement.prototype, "clientWidth", { configurable: true, get: () => width });
	Object.defineProperty(HTMLElement.prototype, "clientHeight", { configurable: true, get: () => height });
	return () => {
		for (const [key, descriptor] of [["clientWidth", original.width], ["clientHeight", original.height]] as const) {
			if (descriptor) Object.defineProperty(HTMLElement.prototype, key, descriptor);
			else delete (HTMLElement.prototype as unknown as Record<string, unknown>)[key];
		}
	};
}

/** Replaces `ResizeObserver` with one the test can fire by hand. */
export function stubResizeObserver() {
	const callbacks = new Set<() => void>();
	const original = window.ResizeObserver;
	class FakeObserver {
		constructor(private readonly callback: () => void) {
			callbacks.add(callback);
		}
		observe() {}
		unobserve() {}
		disconnect() {
			callbacks.delete(this.callback);
		}
	}
	Object.defineProperty(window, "ResizeObserver", { configurable: true, value: FakeObserver, writable: true });
	return {
		fire: () => callbacks.forEach((callback) => callback()),
		observers: () => callbacks.size,
		restore: () => Object.defineProperty(window, "ResizeObserver", { configurable: true, value: original, writable: true }),
	};
}
