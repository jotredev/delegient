import type { MessageBoxOptions } from "electron";

/** The slice of a daemon session the quit warning reads. */
export type QuitSessionFacts = {
	kind?: string;
	status?: string;
	projectId?: string;
	issueId?: string;
	isTerminated?: boolean;
};

export type WorkingWorkers = {
	count: number;
	/** Issue references like "#29", unique and ascending. Empty when no working worker has an issue. */
	issues: string[];
};

/**
 * Workers that stop if the person quits completely: workers actually working
 * (daemon status "working") in a project whose orchestrator is still live, so
 * they belong to a plan the orchestrator coordinates. A standalone task or a
 * project with no orchestrator is the person's own session, not a plan.
 */
export function summarizeWorkingWorkers(sessions: readonly QuitSessionFacts[]): WorkingWorkers {
	const orchestratedProjects = new Set<string>();
	for (const session of sessions) {
		if (session.kind === "orchestrator" && !session.isTerminated && session.projectId) {
			orchestratedProjects.add(session.projectId);
		}
	}
	let count = 0;
	const issueNumbers = new Set<number>();
	for (const session of sessions) {
		if (session.kind !== "worker" || session.isTerminated || session.status !== "working") continue;
		if (!session.projectId || !orchestratedProjects.has(session.projectId)) continue;
		count += 1;
		const match = /(\d+)$/.exec(session.issueId ?? "");
		if (match) issueNumbers.add(Number(match[1]));
	}
	return { count, issues: [...issueNumbers].sort((a, b) => a - b).map((n) => `#${n}`) };
}

export type QuitWorkersCopy = {
	title: string;
	message: string;
	detail: string;
	confirm: string;
	cancel: string;
};

/** The quit confirmation as an OS message box. Cancel is the default and the Escape action. */
export function quitWorkersDialog(copy: QuitWorkersCopy): MessageBoxOptions {
	return {
		type: "warning",
		title: copy.title,
		message: copy.message,
		detail: copy.detail,
		buttons: [copy.cancel, copy.confirm],
		defaultId: 0,
		cancelId: 0,
		noLink: true,
	};
}

/**
 * Decides whether a complete quit may go ahead. With no working worker, or when
 * the sessions cannot be read, it does: a warning must never trap the person in
 * the app. Otherwise the person chooses; only the confirm button proceeds.
 */
export async function confirmQuitWithWorkers(options: {
	readSessions: () => Promise<readonly QuitSessionFacts[] | null>;
	copyFor: (working: WorkingWorkers) => QuitWorkersCopy;
	showMessageBox: (dialog: MessageBoxOptions) => Promise<{ response: number }>;
}): Promise<boolean> {
	let sessions: readonly QuitSessionFacts[] | null;
	try {
		sessions = await options.readSessions();
	} catch {
		return true;
	}
	if (!sessions) return true;
	const working = summarizeWorkingWorkers(sessions);
	if (working.count === 0) return true;
	const { response } = await options.showMessageBox(quitWorkersDialog(options.copyFor(working)));
	return response === 1;
}
