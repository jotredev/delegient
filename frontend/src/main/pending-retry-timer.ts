/**
 * An interval that exists only while something is waiting to be retried, so an
 * idle app keeps no timer waking the process. `sync(pending)` arms or clears it
 * whenever the pending state may have changed; each tick re-checks `isPending`
 * and clears itself once the retry has settled.
 */
export function createPendingRetryTimer(options: { intervalMs: number; isPending: () => boolean; retry: () => void }): { sync(pending: boolean): void } {
	let timer: ReturnType<typeof setInterval> | null = null;
	const clear = () => {
		if (timer) clearInterval(timer);
		timer = null;
	};
	return {
		sync(pending) {
			if (!pending) return clear();
			if (timer) return;
			timer = setInterval(() => {
				if (!options.isPending()) return clear();
				options.retry();
			}, options.intervalMs);
			timer.unref?.();
		},
	};
}
