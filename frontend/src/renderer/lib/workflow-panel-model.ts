import type { components } from "../../api/schema";
import type { WorkspaceFileSummary, WorkspaceFilesResponse, WorkspaceHistoryResponse } from "../hooks/useSessionWorkspaceFiles";
import type { DiffRow } from "./diff-parser";
import type { WorkflowNode, WorkflowPlan } from "./workflow-graph";

export type PlanNode = WorkflowNode;
export type PrRemoteFile = components["schemas"]["PRRemoteFile"];
export type PrCheck = components["schemas"]["SessionPRCheck"];
export type SessionPRThread = components["schemas"]["SessionPRThread"];

export type GateCondition = { id: "ci" | "review" | "conflicts" | "checksRan"; ok: boolean | null };
export type IntegrationGate = {
	/** `noPr` while the worker has no pull request; `no` only for conflicts, which need a person or the worker. */
	verdict: "yes" | "notYet" | "no" | "noPr";
	conditions: GateCondition[];
	/** The conditions that are false right now, in display order. */
	missing: GateCondition["id"][];
};

/**
 * «Can it be integrated into the issue branch?» from the daemon's own facts (`pr.integrable`).
 * The three conditions are always listed; «the checks actually ran» only shows up when it is false,
 * because a green CI that never ran proves nothing.
 */
export function integrationGate(node: PlanNode): IntegrationGate {
	const facts = node.pr?.integrable;
	if (!node.pr || !facts) return { verdict: "noPr", conditions: [], missing: [] };
	const conditions: GateCondition[] = [
		{ id: "ci", ok: facts.ci },
		{ id: "review", ok: facts.approved },
		{ id: "conflicts", ok: facts.noConflicts },
	];
	if (!facts.checksRan) conditions.push({ id: "checksRan", ok: false });
	const missing = conditions.filter((c) => c.ok === false).map((c) => c.id);
	const verdict = missing.length === 0 ? "yes" : facts.noConflicts ? "notYet" : "no";
	return { verdict, conditions, missing };
}

/** The nodes that list `nodeId` in their `dependsOn` (direct dependants only). */
export function unblockedBy(plan: WorkflowPlan, nodeId: string): PlanNode[] {
	return plan.nodes.filter((n) => n.dependsOn.includes(nodeId));
}

export type WorkerOrder = { waitedFor: PlanNode[]; waitsFor: PlanNode[]; unblocks: PlanNode[] };

/** Where a worker sits among the others: what it already had integrated, what it still waits for, who waits for it. */
export function orderAmongWorkers(plan: WorkflowPlan, node: PlanNode): WorkerOrder {
	const byId = new Map(plan.nodes.map((n) => [n.id, n]));
	const waitedFor: PlanNode[] = [];
	const waitsFor: PlanNode[] = [];
	for (const dep of node.dependencies) {
		const target = byId.get(dep.nodeId);
		if (!target) continue;
		(dep.integrated ? waitedFor : waitsFor).push(target);
	}
	return { waitedFor, waitsFor, unblocks: unblockedBy(plan, node.id) };
}

export function summarizeChecks(checks: readonly PrCheck[]): { passed: number; total: number } {
	return { passed: checks.filter((c) => c.status === "passed").length, total: checks.length };
}

// ---- Cambios ----------------------------------------------------------------------------

export type ChangesSelection = { kind: "all" } | { kind: "uncommitted" } | { kind: "commit"; sha: string };
export type ChangesData = { history: WorkspaceHistoryResponse; manifest: WorkspaceFilesResponse };
/** Where Cambios reads from: the worker's own worktree, or (once it is gone) the pull request on GitHub. */
export type ChangesSource = { kind: "workspace" } | { kind: "pr"; number: number; url: string } | { kind: "none" };

/**
 * A worktree that still exists wins. When it is gone (a finished worker whose worktree was removed)
 * the pull request, if the node has one, is the only place the changes still live; with neither there
 * is nothing to show.
 */
export function chooseChangesSource(workspace: ChangesData | null, pr: { number: number; url: string } | null): ChangesSource {
	if (workspace) return { kind: "workspace" };
	return pr ? { kind: "pr", number: pr.number, url: pr.url } : { kind: "none" };
}

/** The PR's files as the rows the changed-file list shows. */
export function prFilesToSummaries(files: readonly PrRemoteFile[]): WorkspaceFileSummary[] {
	return files.map((file) => ({
		path: file.path,
		...(file.previousPath ? { previousPath: file.previousPath } : {}),
		status: file.status,
		additions: file.additions,
		deletions: file.deletions,
		size: file.patch.length,
		binary: false,
	}));
}

export type SelectionTotals = { files: number; additions: number; deletions: number };

const changed = (file: WorkspaceFileSummary) => file.status !== "unmodified";

/** The changed files behind a picker choice: every commit and the work in progress, one commit, or only the uncommitted work. */
export function filesFor(data: ChangesData, selection: ChangesSelection): WorkspaceFileSummary[] {
	if (selection.kind === "all") return data.manifest.files.filter(changed);
	if (selection.kind === "uncommitted") return (data.manifest.sections.uncommitted ?? []).filter(changed);
	return (data.history.commits.find((commit) => commit.sha === selection.sha)?.files ?? []).filter(changed);
}

export function selectionTotals(files: readonly WorkspaceFileSummary[]): SelectionTotals {
	return { files: files.length, additions: files.reduce((sum, f) => sum + f.additions, 0), deletions: files.reduce((sum, f) => sum + f.deletions, 0) };
}

/** The work not in any commit yet, or null when there is none. */
export function uncommittedSummary(data: ChangesData): SelectionTotals | null {
	const files = (data.manifest.sections.uncommitted ?? []).filter(changed);
	return files.length > 0 ? selectionTotals(files) : null;
}

/** The line an editor should open at: the new-file line of the first change, or the old-file line of a pure deletion. */
export function firstChangedLine(rows: readonly DiffRow[]): number | null {
	const row = rows.find((candidate) => candidate.kind === "add" || candidate.kind === "del");
	if (!row) return null;
	return row.newNo ?? row.oldNo;
}

export type LineComment = {
	id: string;
	path: string;
	line: number;
	author: string;
	body: string;
	resolved: boolean;
	isBot: boolean;
	/** The review round whose GitHub review posted the thread, when the daemon says so. */
	round: number | null;
};

/** The review threads that sit on a file and a line, each with the round it belongs to (`rounds[].threadIds`). */
export function threadsToLineComments(threads: readonly SessionPRThread[] | undefined, rounds: ReadonlyArray<{ round: number; threadIds?: string[] }>): LineComment[] {
	const roundOf = new Map<string, number>();
	for (const round of rounds) for (const id of round.threadIds ?? []) roundOf.set(id, round.round);
	const out: LineComment[] = [];
	for (const thread of threads ?? []) {
		if (!thread.path || !thread.line) continue;
		const first = thread.comments[0];
		if (!first) continue;
		out.push({ id: thread.id, path: thread.path, line: thread.line, author: first.author, body: first.body, resolved: thread.resolved, isBot: first.isBot, round: roundOf.get(thread.id) ?? null });
	}
	return out;
}

/** The file to show: the chosen one while it is still listed, else the first file with a reviewer comment, else the first. */
export function resolveSelectedPath(files: readonly WorkspaceFileSummary[], comments: readonly LineComment[], selected: string | null): string | null {
	if (selected && files.some((file) => file.path === selected)) return selected;
	const commented = files.find((file) => comments.some((comment) => comment.path === file.path));
	return (commented ?? files[0])?.path ?? null;
}
