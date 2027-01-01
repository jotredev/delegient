const tails = new Map<string, Promise<unknown>>();

/**
 * Runs one save of a project's configuration at a time. Each save reads the
 * configuration and replaces all of it, so two at once lose one another's edit.
 */
export function inProjectConfigQueue<T>(projectId: string, save: () => Promise<T>, hostId?: string): Promise<T> {
	const key = `${hostId ?? ""}/${projectId}`;
	const run = (tails.get(key) ?? Promise.resolve()).then(() => save());
	tails.set(
		key,
		run.catch(() => undefined),
	);
	return run;
}
