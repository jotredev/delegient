import type { components } from "../../api/schema";
import type { WorkspaceFileSummary, WorkspaceFilesResponse, WorkspaceHistoryResponse } from "../hooks/useSessionWorkspaceFiles";
import type { MessageKey, PluralMessageKey } from "../i18n/messages";
import type { DiffRow } from "./diff-parser";
import type { QueuedSpawn } from "./spawn-response";
import type { WorkflowNode, WorkflowPlan, WorkflowReviewer } from "./workflow-graph";
import { workerPillView } from "./workflow-presentation";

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

// ---- Instrucciones ----------------------------------------------------------------------

export type DeliveredPrompt = components["schemas"]["DeliveredPromptResponse"];

export type InstructionSet = {
	/** The standing instructions Delegient composed (the project's rules, settings, repository context). */
	system: DeliveredPrompt[];
	/** The first task the worker was given. */
	initial: DeliveredPrompt | null;
	/** Every later message, oldest first, with who caused it. */
	corrections: DeliveredPrompt[];
};

const byDelivery = (a: DeliveredPrompt, b: DeliveredPrompt) => Date.parse(a.createdAt) - Date.parse(b.createdAt) || a.id - b.id;

/** What a worker was told: the standing rules, the first task and the corrections after it, in delivery order. */
export function splitInstructions(prompts: readonly DeliveredPrompt[]): InstructionSet {
	const sorted = [...prompts].sort(byDelivery);
	const rest = sorted.filter((prompt) => prompt.role !== "system");
	const initial = rest.find((prompt) => prompt.role === "task") ?? null;
	return { system: sorted.filter((prompt) => prompt.role === "system"), initial, corrections: rest.filter((prompt) => prompt !== initial) };
}

/** The initial text as one block, exactly as delivered: the standing rules first, then the task. */
export function exactInstructionText(set: InstructionSet): string {
	return [...set.system, ...(set.initial ? [set.initial] : [])].map((prompt) => prompt.text).join("\n\n");
}

const originKeys: Record<string, MessageKey> = {
	delegient: "workflow.instructions.origin.delegient",
	orchestrator: "workflow.instructions.origin.orchestrator",
	reviewer: "workflow.instructions.origin.reviewer",
	person: "workflow.instructions.origin.person",
	automation: "workflow.instructions.origin.automation",
};

/** Who caused a prompt, as a message key; null while the daemon does not know (the panel then claims nobody). */
export function originKey(origin: string): MessageKey | null {
	return originKeys[origin] ?? null;
}

/**
 * Who asked for a correction, as a message key; a reviewer's correction delivered with its review round also
 * names that round. Null while the daemon does not know who asked. A missing round is never inferred.
 */
export function correctionAsker(prompt: DeliveredPrompt): { key: MessageKey; round?: number } | null {
	const key = originKey(prompt.origin);
	if (!key) return null;
	const round = prompt.origin === "reviewer" ? prompt.reviewRound : null;
	return round && round > 0 ? { key: "workflow.instructions.origin.reviewerRound", round } : { key };
}

/** The sectioned brief of a node, as the orchestrator registered it. */
export type WorkerBrief = NonNullable<WorkflowPlan["nodes"][number]["brief"]>;

export type BriefRows = {
	goal: string;
	context: string;
	mayTouch: string[];
	mustNotTouch: string[];
	criteria: string[];
	delivery: string[];
};

const trimmed = (items: readonly string[] | undefined) => (items ?? []).map((item) => item.trim()).filter(Boolean);

/** The six rows of the brief, each empty when the orchestrator sent nothing for it. */
export function briefRows(brief: WorkerBrief | undefined): BriefRows {
	return {
		goal: brief?.goal?.trim() ?? "",
		context: brief?.context?.trim() ?? "",
		mayTouch: trimmed(brief?.mayTouch),
		mustNotTouch: trimmed(brief?.mustNotTouch),
		criteria: trimmed(brief?.criteria.map((criterion) => criterion.text)),
		delivery: trimmed(brief?.delivery),
	};
}

/** True when the brief carries at least one row, so the tab can show it by sections. */
export function hasBriefRows(rows: BriefRows): boolean {
	return Boolean(rows.goal || rows.context || rows.mayTouch.length || rows.mustNotTouch.length || rows.criteria.length || rows.delivery.length);
}

/** A path item without the one pair of backticks that wraps it whole (it is shown in monospace anyway). */
export function stripCodeTicks(item: string): string {
	return /^`[^`]+`$/.test(item) ? item.slice(1, -1) : item;
}

export type CorrectionList = { intro: string; items: string[]; closing: string };

const listItem = /^\s*(?:\d+[.)]|[-*\u2022])\s+(.*\S)\s*$/;

/**
 * A correction written as a numbered or bulleted list, split into its lead-in, its items and a closing
 * remark; null when the text has no list, so the caller renders it as plain markdown.
 */
export function parseCorrectionList(text: string): CorrectionList | null {
	const lines = text.split("\n");
	const first = lines.findIndex((line) => listItem.test(line));
	if (first < 0) return null;
	const intro = lines.slice(0, first).join("\n").trim();
	const items: string[] = [];
	const closing: string[] = [];
	let afterBlank = false;
	for (const line of lines.slice(first)) {
		const match = listItem.exec(line);
		if (match) {
			items.push(match[1] ?? "");
			afterBlank = false;
			closing.length = 0;
		} else if (!line.trim()) {
			afterBlank = true;
		} else if (afterBlank || closing.length > 0) {
			closing.push(line.trim());
		} else if (items.length > 0) {
			items[items.length - 1] = `${items[items.length - 1]} ${line.trim()}`;
		}
	}
	return { intro, items, closing: closing.join(" ") };
}

// ---- Actividad --------------------------------------------------------------------------

export type ToolCall = components["schemas"]["ToolCallResponse"];
export type SessionServer = components["schemas"]["SessionServerResponse"];
export type SessionEvent = components["schemas"]["SessionEventResponse"];
export type WorkflowSegment = components["schemas"]["WorkflowSegment"];

export type SkillUse = { name: string; uses: number; firstAt: string; lastAt: string };
export type McpCall = { id: string; name: string; summary: string; at: string };
export type McpUse = { server: string; uses: number; calls: McpCall[] };
export type ToolGroups = { skills: SkillUse[]; mcps: McpUse[] };

/** Skill and MCP calls folded by what they used: a skill by name, an MCP call by its server, each with how often. */
export function groupToolCalls(calls: readonly ToolCall[]): ToolGroups {
	const skills = new Map<string, SkillUse>();
	const mcps = new Map<string, McpUse>();
	for (const call of [...calls].sort((a, b) => Date.parse(a.startedAt) - Date.parse(b.startedAt))) {
		if (call.kind === "skill") {
			const known = skills.get(call.name);
			skills.set(call.name, known ? { ...known, uses: known.uses + 1, lastAt: call.startedAt } : { name: call.name, uses: 1, firstAt: call.startedAt, lastAt: call.startedAt });
		} else if (call.kind === "mcp") {
			const group = mcps.get(call.mcpServer) ?? { server: call.mcpServer, uses: 0, calls: [] };
			group.uses += 1;
			group.calls.push({ id: call.id, name: call.name, summary: call.summary, at: call.startedAt });
			mcps.set(call.mcpServer, group);
		}
	}
	return { skills: [...skills.values()], mcps: [...mcps.values()] };
}

export type CommandKind = { key: MessageKey; values?: Record<string, string> };

/**
 * A plain-words line for the well-known command families, from a closed table. Anything it does not
 * recognise gets no line: the panel never guesses what a command does or how it ended.
 */
export function describeCommand(command: string): CommandKind | null {
	// A leading `cd dir &&`, environment assignments or the `rtk` proxy do not change what the command is.
	const text = command
		.trim()
		.replace(/^cd\s+\S+\s*&&\s*/, "")
		.replace(/^(?:[A-Z_][A-Z0-9_]*=\S*\s+)+/, "")
		.replace(/^rtk\s+/, "");
	if (/^go test\b/.test(text)) return { key: "workflow.activity.cmd.what.goTest" };
	if (/^git push\b/.test(text)) return { key: "workflow.activity.cmd.what.gitPush" };
	if (/^git commit\b/.test(text)) return { key: "workflow.activity.cmd.what.gitCommit" };
	if (/^(?:tsc|tsgo|npx tsc|npx tsgo)\b.*--noEmit\b/.test(text)) return { key: "workflow.activity.cmd.what.typecheck" };
	const script = /^npm run ([\w:.-]+)/.exec(text)?.[1];
	if (script) {
		if (/^(?:frontend:)?typecheck$/.test(script)) return { key: "workflow.activity.cmd.what.typecheck" };
		if (/^dev(?::|$)/.test(script)) return { key: "workflow.activity.cmd.what.devServer" };
		return { key: "workflow.activity.cmd.what.npmScript", values: { script } };
	}
	return null;
}

export type CommandState = "running" | "server" | "ok" | "failed" | "unknown";

/**
 * How a command stands. A call that never reported its end counts as running only while the agent is
 * working, and as a server when the daemon lists a server started by the same command; anything else
 * has no result the panel could honestly state.
 */
export function commandState(call: ToolCall, servers: readonly SessionServer[], agentActive: boolean): CommandState {
	if (call.endedAt === null) {
		if (servers.some((server) => server.command === call.command)) return "server";
		return agentActive ? "running" : "unknown";
	}
	return call.failed ? "failed" : "ok";
}

/** The command the agent is running right now: the newest call without an end, while the agent is working. */
export function runningCommand(calls: readonly ToolCall[], servers: readonly SessionServer[], agentActive: boolean): ToolCall | null {
	if (!agentActive) return null;
	const open = calls.filter((call) => call.kind === "command" && commandState(call, servers, agentActive) === "running");
	return open.sort((a, b) => Date.parse(b.startedAt) - Date.parse(a.startedAt))[0] ?? null;
}

// ---- Historial --------------------------------------------------------------------------

export type HistoryType = "plan" | "prompt" | "command" | "skill" | "mcp" | "server" | "commit" | "pr" | "integration" | "ci" | "review" | "state" | "read" | "edit";
export type HistoryText = { key: MessageKey | PluralMessageKey; values?: Record<string, string | number> } | { text: string };
export type HistoryEvent = { id: string; at: string; type: HistoryType; failed?: boolean; title: HistoryText; detail?: HistoryText; mono?: boolean; monoDetail?: boolean };

export type HistorySources = {
	events: readonly SessionEvent[];
	segments: readonly WorkflowSegment[];
	nodeId: string;
	commits: ReadonlyArray<{ sha: string; headline: string; committedAt?: string | null }>;
	servers: readonly SessionServer[];
	/** The reviewer's agent as the panel names it. */
	reviewer: string;
};

const stateLabelKeys: Record<string, MessageKey> = {
	waiting_deps: "workflow.state.waitingDeps",
	queued: "workflow.state.queued",
	working: "workflow.state.working",
	waiting_ci: "workflow.state.waitingCi",
	in_review: "workflow.state.inReview",
	fixing: "workflow.state.fixing",
	waiting_human: "workflow.state.waitingHuman",
	ready_to_integrate: "workflow.state.readyToIntegrate",
	integrated: "workflow.state.integrated",
	stopped: "workflow.state.terminated",
};

/** The label of a time segment's state; null for a state this panel does not know, which then shows as the raw word. */
export function segmentLabelKey(state: string): MessageKey | null {
	return stateLabelKeys[state] ?? null;
}

function fromEvent(event: SessionEvent, reviewer: string): HistoryEvent | null {
	const base = { id: event.id, at: event.at };
	switch (event.type) {
		case "command":
			return { ...base, type: "command", ...(event.failed ? { failed: true } : {}), title: { text: event.command ?? event.name ?? "" }, mono: true, ...(event.failed ? { detail: event.exitCode != null ? { key: "workflow.activity.cmd.failed" as MessageKey, values: { code: event.exitCode } } : { key: "workflow.activity.cmd.failedNoCode" as MessageKey } } : {}) };
		case "skill":
			return { ...base, type: "skill", title: { text: event.name ?? "" }, mono: true };
		case "mcp":
			return { ...base, type: "mcp", title: { text: event.mcpServer || (event.name ?? "") }, mono: true, ...(event.mcpServer && event.name ? { detail: { text: event.name }, monoDetail: true } : {}) };
		case "file_read":
			return { ...base, type: "read", title: { text: event.path ?? "" }, mono: true };
		case "file_edit":
			return { ...base, type: "edit", ...(event.failed ? { failed: true } : {}), title: { text: event.path ?? "" }, mono: true };
		case "prompt": {
			const origin = event.origin ? originKey(event.origin) : null;
			const key: MessageKey = event.role === "system" ? "workflow.history.prompt.system" : event.role === "correction" ? "workflow.history.prompt.correction" : "workflow.history.prompt.task";
			return { ...base, type: "prompt", title: { key }, ...(origin ? { detail: { key: origin } } : {}) };
		}
		case "review": {
			const key: MessageKey = event.verdict === "approved" ? "workflow.history.review.approved" : event.verdict === "changes_requested" ? "workflow.history.review.changes" : "workflow.history.review.other";
			return { ...base, type: "review", title: { key, values: { agent: reviewer, round: event.round ?? 0 } } };
		}
		case "pr_state": {
			const state = event.prState || "open";
			const key: MessageKey = state === "merged" ? "workflow.history.pr.merged" : state === "closed" ? "workflow.history.pr.closed" : state === "draft" ? "workflow.history.pr.draft" : "workflow.history.pr.open";
			return { ...base, type: state === "merged" ? "integration" : "pr", title: { key, values: { number: event.prNumber ?? 0 } } };
		}
		case "pr_ci": {
			if (event.ci !== "passing" && event.ci !== "failing" && event.ci !== "pending") return null;
			const key: MessageKey = event.ci === "passing" ? "workflow.history.ci.passing" : event.ci === "failing" ? "workflow.history.ci.failing" : "workflow.history.ci.pending";
			return { ...base, type: "ci", ...(event.ci === "failing" ? { failed: true } : {}), title: { key, values: { number: event.prNumber ?? 0 } } };
		}
		default:
			return null;
	}
}

/**
 * Every source of the worker's story as one list, oldest first: the daemon's merged timeline
 * (commands, skills, MCP calls, file reads and edits, prompts, review rounds, PR and CI changes),
 * the node's stopped time («Detenido»), the PR's commits and the servers it
 * switched on and off. Ids dedupe, so refetching a source never repeats an event; back-to-back reads
 * and commits fold into one row each.
 */
export function buildHistoryEvents(sources: HistorySources): HistoryEvent[] {
	const out = new Map<string, HistoryEvent>();
	const add = (event: HistoryEvent | null) => {
		if (event && !Number.isNaN(Date.parse(event.at))) out.set(event.id, event);
	};
	for (const event of sources.events) add(fromEvent(event, sources.reviewer));
	const segments = sources.segments.filter((segment) => segment.nodeId === sources.nodeId && segment.subjectKind === "worker").sort((a, b) => Date.parse(a.startedAt) - Date.parse(b.startedAt));
	segments.forEach((segment, index) => {
		if (index === 0) add({ id: `plan:${segment.id}`, at: segment.startedAt, type: "plan", title: { key: "workflow.history.planned" } });
		// The other states repeat what the PR, CI and review rows already say; only stopped time is its own moment.
		if (segment.state === "stopped") add({ id: `segment:${segment.id}`, at: segment.startedAt, type: "state", title: { key: "workflow.state.terminated" }, detail: { key: "workflow.history.stoppedNote" } });
	});
	for (const commit of sources.commits) add(commit.committedAt ? { id: `commit:${commit.sha}`, at: commit.committedAt, type: "commit", title: { text: commit.headline }, detail: { text: commit.sha.slice(0, 7) }, monoDetail: true } : null);
	for (const server of sources.servers) {
		add({ id: `server:${server.id}:on`, at: server.startedAt, type: "server", title: { key: "workflow.history.server.on" }, detail: { text: server.command }, monoDetail: true });
		if (server.stoppedAt) add({ id: `server:${server.id}:off`, at: server.stoppedAt, type: "server", title: { key: "workflow.history.server.off" }, detail: { text: server.command }, monoDetail: true });
	}
	return groupRuns([...out.values()].sort((a, b) => Date.parse(a.at) - Date.parse(b.at) || a.id.localeCompare(b.id)));
}

const READ_NAMES_SHOWN = 3;
const baseName = (path: string) => path.split(/[\\/]/).filter(Boolean).pop() ?? path;

/** True when a row joins the run before it: a read after a read, a commit after a commit. */
const groupable = (event: HistoryEvent) => (event.type === "read" && !event.failed && "text" in event.title) || (event.type === "commit" && event.id.startsWith("commit:"));

/**
 * Collapses back-to-back reads into «Read 6 files» (the first names below) and back-to-back commits
 * into «4 commits» (first and last hash below), as the mockup draws them. A lone row, or a run that
 * reads one file again and again, stays as it was.
 */
function groupRuns(events: HistoryEvent[]): HistoryEvent[] {
	const out: HistoryEvent[] = [];
	for (let start = 0; start < events.length; ) {
		const first = events[start] as HistoryEvent;
		let end = start + 1;
		if (groupable(first)) while (end < events.length && events[end]?.type === first.type && groupable(events[end] as HistoryEvent)) end++;
		const run = events.slice(start, end);
		start = end;
		if (first.type === "read") {
			const names = [...new Set(run.map((event) => ("text" in event.title ? event.title.text : "")))];
			if (names.length < 2) {
				out.push(first);
				continue;
			}
			const shown = names.slice(0, READ_NAMES_SHOWN).map(baseName).join(", ");
			out.push({ id: `reads:${first.id}`, at: first.at, type: "read", title: { key: "workflow.history.readGroup", values: { count: names.length } }, detail: { text: names.length > READ_NAMES_SHOWN ? `${shown}…` : shown }, monoDetail: true });
		} else if (first.type === "commit" && run.length > 1) {
			const hashes = run.map((event) => (event.detail && "text" in event.detail ? event.detail.text : ""));
			out.push({ id: `commits:${first.id}`, at: first.at, type: "commit", title: { key: "workflow.history.commitGroup", values: { count: run.length } }, detail: { text: hashes.length > 2 ? `${hashes[0]} … ${hashes[hashes.length - 1]}` : hashes.join(", ") }, monoDetail: true });
		} else {
			out.push(...run);
		}
	}
	return out;
}

// ---- Revisor, Issue and PR final --------------------------------------------------------------------

export type ReviewerRound = WorkflowReviewer["rounds"][number];
export type RuleCheck = ReviewerRound["ruleChecks"][number];

export type RoundVerdict = "approved" | "changes_requested" | "running" | "none";

/**
 * What a round said. The daemon's verdict is only `approved` or `changes_requested`; any other value is
 * «no verdict», except on the round the reviewer is working on right now (`running`).
 */
export function roundVerdict(round: Pick<ReviewerRound, "verdict">, running: boolean): RoundVerdict {
	if (round.verdict === "approved" || round.verdict === "changes_requested") return round.verdict;
	return running ? "running" : "none";
}

/** The newest round, or null before the first review. */
export function lastRound(reviewer: Pick<WorkflowReviewer, "rounds">): ReviewerRound | null {
	return reviewer.rounds.reduce<ReviewerRound | null>((latest, round) => (latest === null || round.round > latest.round ? round : latest), null);
}

/** «What happens next» for a reviewer, from its derived status and whether its worker is already integrated. */
export function reviewerNextKey(status: WorkflowReviewer["status"], integrated: boolean): MessageKey {
	switch (status) {
		case "no_pr": return "workflow.reviewer.next.waiting_pr";
		case "scheduled": return "workflow.reviewer.next.scheduled";
		case "reviewing": return "workflow.reviewer.next.reviewing";
		case "approved": return integrated ? "workflow.reviewer.next.integrated" : "workflow.reviewer.next.approved";
		case "changes_requested": return "workflow.reviewer.next.changes_requested";
		case "cancelled": return "workflow.reviewer.next.cancelled";
		case "retrying": return "workflow.reviewer.next.retrying";
		case "failed": return "workflow.reviewer.next.failed";
	}
}

const REVIEWER_FAILURE_REASONS: ReadonlySet<string> = new Set([
	"preflight_failed",
	"launch_failed",
	"never_started",
	"exited_during_launch",
	"turn_ended_without_submit",
	"process_exited",
	"timed_out",
	"daemon_restarted",
	"cancel_unconfirmed",
]);

/**
 * The reviewer's failing streak since its last verdict, or null when there is none. Only a reviewer that is
 * failed or retrying reports it: once a new pass is scheduled or running, the old streak is history. An
 * unrecognized reason reads as unknown.
 */
export function reviewerFailureView(reviewer: Pick<WorkflowReviewer, "status" | "failedAttempts" | "lastFailure">): { attempts: number; reasonKey: MessageKey; at: string } | null {
	if (reviewer.status !== "failed" && reviewer.status !== "retrying") return null;
	if (!(reviewer.failedAttempts > 0)) return null;
	const reason = reviewer.lastFailure?.reason ?? "";
	return {
		attempts: reviewer.failedAttempts,
		reasonKey: `workflow.reviewer.failure.reason.${REVIEWER_FAILURE_REASONS.has(reason) ? reason : "unknown"}` as MessageKey,
		at: reviewer.lastFailure?.at ?? "",
	};
}

/**
 * The project rules the reviewer checked, from the last round. `unavailable` when the review predates the rules,
 * `pending` while there is nothing to list yet or a rule is still open, `done` once every listed rule has an answer.
 */
export function ruleChecksOf(reviewer: Pick<WorkflowReviewer, "rounds" | "ruleChecksAvailable">): { intro: "unavailable" | "pending" | "done"; checks: RuleCheck[] } {
	if (!reviewer.ruleChecksAvailable) return { intro: "unavailable", checks: [] };
	const checks = lastRound(reviewer)?.ruleChecks ?? [];
	return { intro: checks.length === 0 || checks.some((check) => check.status === "pending") ? "pending" : "done", checks };
}

const WAITING_STATES: ReadonlySet<PlanNode["state"]> = new Set(["queued", "waiting_deps"]);

/** The nodes that are sub-issues of the plan (a sync node is not one). */
export function subIssueNodes(plan: WorkflowPlan): PlanNode[] {
	return plan.nodes.filter((node) => node.kind !== "sync");
}

/**
 * How many sub-issues are done, in progress or still waiting: the «1 integrated · 2 working · 1 waiting» line.
 * Counted from the derived status the pill shows (`workerPillView`), not the timing state: a worker with a
 * live session is working even when its status is grey (e.g. «Needs orchestrator»); only a node without a
 * session that is queued or waits on dependencies is waiting. Failed and terminated nodes count in none.
 */
export function issueTally(plan: WorkflowPlan): { total: number; integrated: number; working: number; waiting: number } {
	const nodes = subIssueNodes(plan);
	let integrated = 0;
	let working = 0;
	let waiting = 0;
	for (const node of nodes) {
		const { tone } = workerPillView(node);
		if (tone === "merged") integrated++;
		else if (tone === "failure") continue;
		else if (tone === "idle") {
			if (node.displayStatus) working++;
			else if (WAITING_STATES.has(node.state)) waiting++;
		} else working++;
	}
	return { total: nodes.length, integrated, working, waiting };
}

/** The orchestrator's estimate for the whole issue: the sum of the workers' estimates, only when EVERY worker has one. */
export function estimateTotal(plan: WorkflowPlan): number | null {
	const nodes = subIssueNodes(plan);
	if (nodes.length === 0 || nodes.some((node) => node.estimateSeconds === null)) return null;
	return nodes.reduce((sum, node) => sum + (node.estimateSeconds ?? 0), 0);
}

export type FinalPrChecklist = {
	subIssues: { done: number; total: number; ok: boolean };
	/** `null` while the CI has not run (or the PR is not open). */
	ci: boolean | null;
	conflicts: boolean | null;
	/** `null` when the daemon does not say how far the issue branch is from main. */
	upToDate: { ok: boolean; behind: number } | null;
	/** The person's own review: `null` until GitHub says approved (or the PR is merged), `false` when changes were requested. */
	yourReview: boolean | null;
	verdict: "yes" | "notYet";
};

/** «Can it be integrated into main?» from the daemon's facts only; whatever it does not say stays `null`, never green. */
export function finalPrChecklist(plan: WorkflowPlan): FinalPrChecklist {
	const nodes = subIssueNodes(plan);
	const done = nodes.filter((node) => node.state === "integrated").length;
	const pr = plan.finalPr;
	const ci = !pr || pr.ci === "unknown" || pr.ci === "pending" ? null : pr.ci === "passing";
	const conflicts = !pr || !pr.mergeability ? null : pr.mergeability === "conflicting" ? false : pr.mergeability === "mergeable" || pr.mergeability === "merged" ? true : null;
	const behind = plan.issue.sync?.behindDefault;
	const upToDate = behind === undefined ? null : { behind, ok: behind === 0 };
	const subIssues = { done, ok: nodes.length > 0 && done === nodes.length, total: nodes.length };
	const decision = pr?.reviewDecision.toLowerCase() ?? "";
	const yourReview = pr?.state === "merged" || decision === "approved" ? true : decision === "changes_requested" ? false : null;
	return {
		ci,
		conflicts,
		subIssues,
		upToDate,
		verdict: subIssues.ok && ci === true && conflicts !== false ? "yes" : "notYet",
		yourReview,
	};
}

/** The project's queued entry for a node's sub-issue, while the node has no worker yet. */
export function queuedEntryFor(node: PlanNode, entries: readonly QueuedSpawn[]): QueuedSpawn | null {
	if (node.workerSessionId) return null;
	return entries.find((entry) => entry.issueNumber !== undefined && entry.issueNumber === node.subIssue.number) ?? null;
}
