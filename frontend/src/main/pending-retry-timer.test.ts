import { afterEach, describe, expect, it, vi } from "vitest";
import { createPendingRetryTimer } from "./pending-retry-timer";

describe("createPendingRetryTimer", () => {
	afterEach(() => vi.useRealTimers());

	it("holds no timer until a retry is pending, then ticks while it stays pending", () => {
		vi.useFakeTimers();
		let pending = false;
		const retry = vi.fn();
		const timer = createPendingRetryTimer({ intervalMs: 1_000, isPending: () => pending, retry });
		timer.sync(false);
		expect(vi.getTimerCount()).toBe(0);
		pending = true;
		timer.sync(true);
		timer.sync(true);
		expect(vi.getTimerCount()).toBe(1);
		vi.advanceTimersByTime(3_000);
		expect(retry).toHaveBeenCalledTimes(3);
	});

	it("clears the timer when the retry settles, from a sync or from a tick", () => {
		vi.useFakeTimers();
		let pending = true;
		const retry = vi.fn();
		const timer = createPendingRetryTimer({ intervalMs: 1_000, isPending: () => pending, retry });
		timer.sync(true);
		timer.sync(false);
		expect(vi.getTimerCount()).toBe(0);
		timer.sync(true);
		pending = false;
		vi.advanceTimersByTime(1_000);
		expect(retry).not.toHaveBeenCalled();
		expect(vi.getTimerCount()).toBe(0);
	});
});
