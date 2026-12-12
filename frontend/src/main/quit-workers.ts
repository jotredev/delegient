import type { MessageBoxOptions } from "electron";
import type { AppLocale } from "../shared/ui-locale";
import { trayCatalogs } from "./tray-catalog.generated";

/** The slice of a daemon session the quit warning reads. */
export type QuitSessionFacts = {
	id?: string;
	kind?: string;
	status?: string;
	projectId?: string;
	isTerminated?: boolean;
};

/** The slice of a workflow plan (#32) the quit warning reads. */
export type QuitPlanFacts = {
	status?: string;
	issue?: { number?: number | null } | null;
	nodes?: readonly { workerSessionId?: string | null }[];
};

export type WorkingWorkers = {
	count: number;
	/** Parent issues of the plans that have working workers, like "#19", unique and ascending. */
	issues: string[];
};

/** A plan the orchestrator is still running: one that is neither integrated nor abandoned. */
function isActivePlan(plan: QuitPlanFacts): boolean {
	return plan.status !== "integrated" && plan.status !== "abandoned";
}

/** Projects with working workers: the only ones whose plans the quit warning needs. */
export function projectsWithWorkingWorkers(sessions: readonly QuitSessionFacts[]): string[] {
	const projects = new Set<string>();
	for (const session of sessions) {
		if (session.kind === "worker" && !session.isTerminated && session.status === "working" && session.projectId) projects.add(session.projectId);
	}
	return [...projects];
}

/**
 * Workers that stop if the person quits completely: workers actually working
 * (daemon status "working") that belong to an active orchestrator workflow
 * plan. A standalone task is the person's own session, not a plan. The issues
 * named are the plans' parent issues, not the workers' sub-issues.
 */
export function summarizeWorkingWorkers(sessions: readonly QuitSessionFacts[], plans: readonly QuitPlanFacts[]): WorkingWorkers {
	const working = new Set<string>();
	for (const session of sessions) {
		if (session.id && session.kind === "worker" && !session.isTerminated && session.status === "working") working.add(session.id);
	}
	let count = 0;
	const parents = new Set<number>();
	const counted = new Set<string>();
	for (const plan of plans) {
		if (!isActivePlan(plan)) continue;
		for (const node of plan.nodes ?? []) {
			const id = node.workerSessionId;
			if (!id || !working.has(id) || counted.has(id)) continue;
			counted.add(id);
			count += 1;
			if (plan.issue?.number) parents.add(plan.issue.number);
		}
	}
	return { count, issues: [...parents].sort((a, b) => a - b).map((n) => `#${n}`) };
}

export type QuitWorkersCopy = {
	title: string;
	message: string;
	detail: string;
	confirm: string;
	cancel: string;
};

function fill(template: string, vars: Record<string, string | number>): string {
	return template.replace(/\{\{(\w+)\}\}/g, (match, key: string) => String(vars[key] ?? match));
}

/** The dialog's text in the person's language, with the plural form for the worker count. */
export function quitWorkersCopy(locale: AppLocale, working: WorkingWorkers): QuitWorkersCopy {
	const catalog = trayCatalogs[locale] ?? trayCatalogs.en;
	const base = working.issues.length > 0 ? "tray.quitWorkers.message" : "tray.quitWorkers.messageNoIssue";
	const form = new Intl.PluralRules(locale).select(working.count);
	const template = catalog[`${base}_${form}`] ?? catalog[`${base}_other`] ?? "";
	return {
		title: catalog["tray.quitWorkers.title"],
		message: fill(template, { count: working.count, issues: working.issues.join(", ") }),
		detail: catalog["tray.quitWorkers.detail"],
		confirm: catalog["tray.quitWorkers.confirm"],
		cancel: catalog["tray.quitWorkers.cancel"],
	};
}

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
 * the sessions or plans cannot be read, it does: a warning must never trap the person in
 * the app. Otherwise the person chooses; only the confirm button proceeds.
 */
export async function confirmQuitWithWorkers(options: {
	readSessions: () => Promise<readonly QuitSessionFacts[] | null>;
	/** The workflow plans of these projects; null when they cannot be read. */
	readPlans: (projectIds: readonly string[]) => Promise<readonly QuitPlanFacts[] | null>;
	copyFor: (working: WorkingWorkers) => QuitWorkersCopy;
	showMessageBox: (dialog: MessageBoxOptions) => Promise<{ response: number }>;
}): Promise<boolean> {
	let sessions: readonly QuitSessionFacts[] | null;
	let plans: readonly QuitPlanFacts[] | null;
	try {
		sessions = await options.readSessions();
		if (!sessions) return true;
		const projects = projectsWithWorkingWorkers(sessions);
		if (projects.length === 0) return true;
		plans = await options.readPlans(projects);
	} catch {
		return true;
	}
	if (!plans) return true;
	const working = summarizeWorkingWorkers(sessions, plans);
	if (working.count === 0) return true;
	const { response } = await options.showMessageBox(quitWorkersDialog(options.copyFor(working)));
	return response === 1;
}
