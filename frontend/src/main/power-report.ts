/**
 * Forwards the Mac's sleep and wake notices (Electron `powerMonitor`) to the
 * daemon, which records sleep as stopped time on the workflow plans. The wake
 * report carries when the sleep began, so the whole sleep is recorded even if
 * the suspend notice did not reach the daemon before the Mac slept.
 */
export type PowerBody = { state: "suspend"; at: string } | { state: "resume"; suspendedAt?: string };

export function createPowerReporter(options: { post: (body: PowerBody) => Promise<unknown>; now: () => Date }) {
	let suspendedAt: string | undefined;
	const send = async (body: PowerBody): Promise<void> => {
		try {
			await options.post(body);
		} catch {
			// The daemon may be down or restarting; time keeping must never break the app.
		}
	};
	return {
		async suspend(): Promise<void> {
			suspendedAt = options.now().toISOString();
			await send({ state: "suspend", at: suspendedAt });
		},
		async resume(): Promise<void> {
			const since = suspendedAt;
			suspendedAt = undefined;
			await send(since ? { state: "resume", suspendedAt: since } : { state: "resume" });
		},
	};
}
