import { describe, expect, it } from "vitest";
import { workflowDemoPlan } from "../dev/workflow-demo-fixture";
import type { WorkflowNode } from "./workflow-graph";
import { parseUnifiedDiff } from "./diff-parser";
import { type ChangesData, briefRows, hasBriefRows, parseCorrectionList, stripCodeTicks, buildHistoryEvents, chooseChangesSource, commandState, correctionAsker, type DeliveredPrompt, describeCommand, exactInstructionText, groupToolCalls, originKey, runningCommand, segmentLabelKey, splitInstructions, type SessionEvent, type SessionServer, type ToolCall, type WorkflowSegment, filesFor, firstChangedLine, integrationGate, orderAmongWorkers, prFilesToSummaries, resolveSelectedPath, selectionTotals, summarizeChecks, threadsToLineComments, unblockedBy, uncommittedSummary, queuedEntryFor, reviewerFailureView } from "./workflow-panel-model";

const plan = workflowDemoPlan("midflight", "orch");
const node = (number: number) => plan.nodes.find((n) => n.subIssue.number === number) as WorkflowNode;
const withPr = (integrable: Partial<NonNullable<WorkflowNode["pr"]>["integrable"]>): WorkflowNode => {
	const base = node(43);
	return { ...base, pr: { ...(base.pr as NonNullable<WorkflowNode["pr"]>), integrable: { approved: true, checksRan: true, ci: true, noConflicts: true, ...integrable } } };
};

describe("integrationGate", () => {
	it("says noPr and lists no condition while the worker has no PR", () => {
		expect(integrationGate({ ...node(43), pr: null })).toEqual({ verdict: "noPr", conditions: [], missing: [] });
	});

	it("says yes when everything holds", () => {
		const gate = integrationGate(withPr({}));
		expect(gate.verdict).toBe("yes");
		expect(gate.conditions.map((c) => [c.id, c.ok])).toEqual([["ci", true], ["review", true], ["conflicts", true]]);
		expect(gate.missing).toEqual([]);
	});

	it("says notYet and names what is missing when the checks did not run", () => {
		const gate = integrationGate(withPr({ checksRan: false }));
		expect(gate.verdict).toBe("notYet");
		expect(gate.missing).toEqual(["checksRan"]);
	});

	it("says notYet while the reviewer has not approved", () => {
		const gate = integrationGate(withPr({ approved: false }));
		expect(gate.verdict).toBe("notYet");
		expect(gate.missing).toEqual(["review"]);
	});

	it("says no when there are conflicts", () => {
		const gate = integrationGate(withPr({ noConflicts: false, approved: false }));
		expect(gate.verdict).toBe("no");
		expect(gate.missing).toEqual(["review", "conflicts"]);
	});
});

describe("unblockedBy", () => {
	it("returns only the direct dependants", () => {
		expect(unblockedBy(plan, node(41).id).map((n) => n.subIssue.number)).toEqual([43, 44]);
		expect(unblockedBy(plan, node(44).id)).toEqual([]);
	});
});

describe("orderAmongWorkers", () => {
	it("splits what it waited for, still waits for and unblocks", () => {
		const done = orderAmongWorkers(plan, node(41));
		expect(done).toEqual({ waitedFor: [], waitsFor: [], unblocks: [43, 44].map((n) => node(n)) });
		const last = orderAmongWorkers(plan, node(44));
		expect(last.waitsFor.map((n) => n.subIssue.number)).toEqual([42, 43]);
		expect(last.waitedFor.map((n) => n.subIssue.number)).toEqual([41]);
		expect(last.unblocks).toEqual([]);
		const fixing = orderAmongWorkers(plan, node(43));
		expect(fixing.waitedFor.map((n) => n.subIssue.number)).toEqual([41]);
	});

	it("is empty for a worker that depends on nobody and blocks nobody", () => {
		const alone = { ...plan, nodes: [{ ...node(42), dependsOn: [], dependencies: [] }] };
		expect(orderAmongWorkers(alone, alone.nodes[0] as WorkflowNode)).toEqual({ waitedFor: [], waitsFor: [], unblocks: [] });
	});
});

describe("summarizeChecks", () => {
	it("counts the checks that passed", () => {
		expect(summarizeChecks([{ name: "a", status: "passed" }, { name: "b", status: "failed" }, { name: "c", status: "passed" }])).toEqual({ passed: 2, total: 3 });
		expect(summarizeChecks([])).toEqual({ passed: 0, total: 0 });
	});
});

describe("changes helpers", () => {
	const file = (path: string, status: "added" | "modified" | "deleted" | "unmodified" = "modified", additions = 1, deletions = 0) => ({ additions, binary: false, deletions, path, size: 1, status });
	const data = {
		history: { commits: [{ author: "a", files: [file("a.go", "added", 5), file("b.go", "modified", 2, 1)], sha: "s1", subject: "one", timestamp: "t1" }, { author: "a", files: [file("c.go")], sha: "s2", subject: "two", timestamp: "t2" }], sessionId: "w" },
		manifest: { commits: [], files: [file("a.go", "added", 5), file("b.go", "modified", 2, 1), file("c.go"), file("same.go", "unmodified")], sections: { committed: [], staged: [], unstaged: [], untracked: [], uncommitted: [file("c.go"), file("old.go", "deleted", 0, 9)] }, sessionId: "w", summary: { additions: 8, deletions: 1, files: 3 }, truncated: false },
	} as unknown as ChangesData;

	it("lists the files of each selection and drops unmodified ones", () => {
		expect(filesFor(data, { kind: "all" }).map((f) => f.path)).toEqual(["a.go", "b.go", "c.go"]);
		expect(filesFor(data, { kind: "commit", sha: "s1" }).map((f) => f.path)).toEqual(["a.go", "b.go"]);
		expect(filesFor(data, { kind: "uncommitted" }).map((f) => f.path)).toEqual(["c.go", "old.go"]);
		expect(filesFor(data, { kind: "commit", sha: "gone" })).toEqual([]);
	});

	it("totals the files of a selection", () => {
		expect(selectionTotals(filesFor(data, { kind: "commit", sha: "s1" }))).toEqual({ files: 2, additions: 7, deletions: 1 });
		expect(uncommittedSummary(data)).toEqual({ files: 2, additions: 1, deletions: 9 });
		expect(uncommittedSummary({ ...data, manifest: { ...data.manifest, sections: { ...data.manifest.sections, uncommitted: [] } } })).toBeNull();
	});

	it("finds the first changed line: the new line of an addition, the old line of a pure deletion", () => {
		const added = parseUnifiedDiff("@@ -12,3 +12,4 @@\n ctx\n ctx\n+new\n ctx");
		expect(firstChangedLine(added)).toBe(14);
		expect(firstChangedLine(parseUnifiedDiff("@@ -0,0 +1,2 @@\n+a\n+b"))).toBe(1);
		expect(firstChangedLine(parseUnifiedDiff("@@ -5,2 +4,1 @@\n ctx\n-gone"))).toBe(6);
		expect(firstChangedLine([])).toBeNull();
	});

	it("keeps only the threads that sit on a file and line, with the round they belong to", () => {
		const thread = (id: string, path?: string, line?: number) => ({ comments: [{ author: "bot", body: "text", id: `${id}-c`, isBot: true }], id, line, path, resolved: id === "t2" });
		const comments = threadsToLineComments([thread("t1", "a.go", 3), thread("t2", "a.go", 9), thread("t3"), thread("t4", "a.go")], [{ round: 2, threadIds: ["t2"] }, { round: 1, threadIds: ["t1"] }]);
		expect(comments.map((c) => [c.id, c.path, c.line, c.resolved, c.round])).toEqual([["t1", "a.go", 3, false, 1], ["t2", "a.go", 9, true, 2]]);
		expect(threadsToLineComments(undefined, [])).toEqual([]);
	});

	it("keeps a valid selection and otherwise picks the first file with a comment, else the first file", () => {
		const files = [file("a.go"), file("b.go"), file("c.go")];
		const comments = [{ id: "t", path: "b.go", line: 1, author: "x", body: "y", resolved: false, isBot: false, round: null }];
		expect(resolveSelectedPath(files, comments, "c.go")).toBe("c.go");
		expect(resolveSelectedPath(files, comments, "gone.go")).toBe("b.go");
		expect(resolveSelectedPath(files, [], null)).toBe("a.go");
		expect(resolveSelectedPath([], comments, "a.go")).toBeNull();
	});

	it("reads from the worktree while it exists, whatever the pull request says", () => {
		expect(chooseChangesSource(data, { number: 56, url: "https://github.com/acme/app/pull/56" })).toEqual({ kind: "workspace" });
		expect(chooseChangesSource(data, null)).toEqual({ kind: "workspace" });
	});

	it("falls back to the pull request when the worktree is gone and the node has one", () => {
		expect(chooseChangesSource(null, { number: 56, url: "https://github.com/acme/app/pull/56" })).toEqual({ kind: "pr", number: 56, url: "https://github.com/acme/app/pull/56" });
	});

	it("has nothing to show when the worktree is gone and there is no pull request", () => {
		expect(chooseChangesSource(null, null)).toEqual({ kind: "none" });
	});

	it("turns the pull request's files into list rows, keeping the rename source", () => {
		const rows = prFilesToSummaries([
			{ path: "a.go", status: "modified", additions: 3, deletions: 1, patch: "@@ -1 +1 @@" },
			{ path: "b.go", previousPath: "old.go", status: "renamed", additions: 0, deletions: 0, patch: "" },
		]);
		expect(rows.map((row) => [row.path, row.previousPath, row.status, row.additions, row.deletions])).toEqual([
			["a.go", undefined, "modified", 3, 1],
			["b.go", "old.go", "renamed", 0, 0],
		]);
	});
});

const prompt = (id: number, role: "system" | "task" | "correction", createdAt: string, origin: "" | "delegient" | "orchestrator" | "reviewer" | "person" | "automation" = "", text = `text ${id}`) => ({ createdAt, id, origin, role, text });

describe("splitInstructions", () => {
	it("separates the standing rules, the first task and the corrections, in delivery order", () => {
		const set = splitInstructions([
			prompt(4, "correction", "2026-12-09T12:30:00Z", "person"),
			prompt(2, "task", "2026-12-09T12:00:01Z", "orchestrator"),
			prompt(1, "system", "2026-12-09T12:00:00Z", "delegient"),
			prompt(3, "correction", "2026-12-09T12:10:00Z", "reviewer"),
		]);
		expect(set.system.map((p) => p.id)).toEqual([1]);
		expect(set.initial?.id).toBe(2);
		expect(set.corrections.map((p) => [p.id, p.origin])).toEqual([[3, "reviewer"], [4, "person"]]);
	});

	it("treats a second task as a correction and finds no initial text without a task", () => {
		expect(splitInstructions([prompt(1, "task", "2026-12-09T12:00:00Z"), prompt(2, "task", "2026-12-09T12:05:00Z")]).corrections.map((p) => p.id)).toEqual([2]);
		expect(splitInstructions([prompt(1, "system", "2026-12-09T12:00:00Z")]).initial).toBeNull();
		expect(splitInstructions([])).toEqual({ system: [], initial: null, corrections: [] });
	});

	it("joins the standing rules and the task exactly as delivered, without the corrections", () => {
		const set = splitInstructions([prompt(1, "system", "2026-12-09T12:00:00Z", "delegient", "RULES"), prompt(2, "task", "2026-12-09T12:00:01Z", "orchestrator", "TASK"), prompt(3, "correction", "2026-12-09T12:10:00Z", "person", "FIX")]);
		expect(exactInstructionText(set)).toBe("RULES\n\nTASK");
	});

	it("names an origin only when the daemon knows it", () => {
		expect(originKey("orchestrator")).toBe("workflow.instructions.origin.orchestrator");
		expect(originKey("")).toBeNull();
		expect(originKey("somebody new")).toBeNull();
	});

	it("adds the review round only to a reviewer's correction that carries one", () => {
		const correction = (origin: DeliveredPrompt["origin"], reviewRound?: number | null): DeliveredPrompt => ({ createdAt: "2026-12-13T12:00:00Z", id: 1, origin, role: "correction", text: "x", reviewRound });
		expect(correctionAsker(correction("reviewer", 2))).toEqual({ key: "workflow.instructions.origin.reviewerRound", round: 2 });
		expect(correctionAsker(correction("reviewer"))).toEqual({ key: "workflow.instructions.origin.reviewer" });
		expect(correctionAsker(correction("reviewer", null))).toEqual({ key: "workflow.instructions.origin.reviewer" });
		expect(correctionAsker(correction("orchestrator", 3))).toEqual({ key: "workflow.instructions.origin.orchestrator" });
		expect(correctionAsker(correction("", 2))).toBeNull();
	});
});

describe("describeCommand", () => {
	it.each([
		["go test ./internal/auth/...", "workflow.activity.cmd.what.goTest", undefined],
		["npm run frontend:typecheck", "workflow.activity.cmd.what.typecheck", undefined],
		["npm run typecheck", "workflow.activity.cmd.what.typecheck", undefined],
		["npx tsc --noEmit -p frontend", "workflow.activity.cmd.what.typecheck", undefined],
		["npm run dev:web", "workflow.activity.cmd.what.devServer", undefined],
		["npm run dev", "workflow.activity.cmd.what.devServer", undefined],
		["npm run lint", "workflow.activity.cmd.what.npmScript", { script: "lint" }],
		["git push origin orchestrator/sub-41/root", "workflow.activity.cmd.what.gitPush", undefined],
		["git commit -m 'feat: x'", "workflow.activity.cmd.what.gitCommit", undefined],
		["cd frontend && npm run lint", "workflow.activity.cmd.what.npmScript", { script: "lint" }],
		["CI=1 rtk go test ./...", "workflow.activity.cmd.what.goTest", undefined],
	])("explains %s", (command, key, values) => {
		expect(describeCommand(command)).toEqual(values ? { key, values } : { key });
	});

	it("says nothing about a command it does not know", () => {
		expect(describeCommand("rm -rf build")).toBeNull();
		expect(describeCommand("npm install left-pad")).toBeNull();
		expect(describeCommand("make test")).toBeNull();
	});
});

const call = (over: Partial<ToolCall>): ToolCall => ({ category: "", command: "", durationMs: null, endedAt: null, exitCode: null, failed: false, id: "c", kind: "command", mcpServer: "", name: "Bash", output: "", outputTruncated: false, startedAt: "2026-12-09T12:00:00Z", summary: "", ...over });
const server = (over: Partial<SessionServer>): SessionServer => ({ command: "npm run dev:web", id: 1, port: 5173, running: true, startedAt: "2026-12-09T12:00:00Z", stoppedAt: null, url: "http://localhost:5173/", ...over });

describe("groupToolCalls", () => {
	it("folds skills by name and MCP calls by server with how often each was used", () => {
		const groups = groupToolCalls([
			call({ id: "1", kind: "skill", name: "tdd", startedAt: "2026-12-09T12:03:00Z" }),
			call({ id: "2", kind: "mcp", mcpServer: "context7", name: "query-docs", summary: "oauth2", startedAt: "2026-12-09T12:05:00Z" }),
			call({ id: "3", kind: "skill", name: "tdd", startedAt: "2026-12-09T12:01:00Z" }),
			call({ id: "4", kind: "mcp", mcpServer: "playwright", name: "navigate", startedAt: "2026-12-09T12:06:00Z" }),
			call({ id: "5", kind: "mcp", mcpServer: "context7", name: "resolve", startedAt: "2026-12-09T12:04:00Z" }),
			call({ id: "6", kind: "command", command: "ls" }),
		]);
		expect(groups.skills).toEqual([{ name: "tdd", uses: 2, firstAt: "2026-12-09T12:01:00Z", lastAt: "2026-12-09T12:03:00Z" }]);
		expect(groups.mcps.map((m) => [m.server, m.uses, m.calls.map((c) => c.id)])).toEqual([["context7", 2, ["5", "2"]], ["playwright", 1, ["4"]]]);
	});
});

describe("commandState", () => {
	it("is running only while the agent works, a server when the daemon lists it, and unknown otherwise", () => {
		const open = call({ command: "npm run frontend:typecheck" });
		expect(commandState(open, [], true)).toBe("running");
		expect(commandState(open, [], false)).toBe("unknown");
		expect(commandState(call({ command: "npm run dev:web" }), [server({})], true)).toBe("server");
		expect(commandState(call({ command: "npm run dev:web" }), [server({})], false)).toBe("server");
	});

	it("reads the outcome of a call that ended", () => {
		expect(commandState(call({ endedAt: "2026-12-09T12:00:05Z" }), [], false)).toBe("ok");
		expect(commandState(call({ endedAt: "2026-12-09T12:00:05Z", failed: true, exitCode: 2 }), [], true)).toBe("failed");
	});

	it("picks the newest running command and none while the agent is not working", () => {
		const calls = [call({ id: "old", command: "a", startedAt: "2026-12-09T12:00:00Z" }), call({ id: "new", command: "b", startedAt: "2026-12-09T12:05:00Z" }), call({ id: "done", endedAt: "2026-12-09T12:06:00Z", startedAt: "2026-12-09T12:06:00Z" })];
		expect(runningCommand(calls, [], true)?.id).toBe("new");
		expect(runningCommand(calls, [], false)).toBeNull();
	});
});

describe("buildHistoryEvents", () => {
	const base = { nodeId: "node-43", commits: [], servers: [], reviewer: "Codex", events: [], segments: [] };
	const event = (over: Partial<SessionEvent>): SessionEvent => ({ at: "2026-12-09T12:00:00Z", id: "e", type: "command", ...over });
	const segment = (id: number, state: string, startedAt: string, nodeId = "node-43"): WorkflowSegment => ({ endedAt: null, id, nodeId, startedAt, state, subjectId: "worker-43", subjectKind: "worker" });

	it("merges the five sources oldest first, with no repeats", () => {
		const list = buildHistoryEvents({
			...base,
			events: [
				event({ id: "tool:2", at: "2026-12-09T12:10:00Z", command: "go test ./...", failed: true, exitCode: 1 }),
				event({ id: "review:r1", at: "2026-12-09T12:40:00Z", type: "review", round: 1, verdict: "changes_requested" }),
				event({ id: "tool:1", at: "2026-12-09T12:05:00Z", type: "skill", name: "tdd" }),
			],
			segments: [segment(1, "queued", "2026-12-09T11:59:00Z"), segment(2, "working", "2026-12-09T12:00:00Z")],
			commits: [{ sha: "a1f3c9e5d0", headline: "Add refresh", committedAt: "2026-12-09T12:20:00Z" }],
			servers: [server({ id: 7, startedAt: "2026-12-09T12:12:00Z", stoppedAt: "2026-12-09T12:18:00Z" })],
		});
		expect(list.map((e) => e.id)).toEqual(["plan:1", "tool:1", "tool:2", "server:7:on", "server:7:off", "commit:a1f3c9e5d0", "review:r1"]);
		expect(new Set(list.map((e) => e.id)).size).toBe(list.length);
		expect(list.find((e) => e.id === "tool:2")?.detail).toEqual({ key: "workflow.activity.cmd.failed", values: { code: 1 } });
		expect(list.find((e) => e.id === "review:r1")?.title).toEqual({ key: "workflow.history.review.changes", values: { agent: "Codex", round: 1 } });
		expect(list.find((e) => e.id === "commit:a1f3c9e5d0")?.detail).toEqual({ text: "a1f3c9e" });
	});

	it("shows a stopped segment as «Detenido» with the note that it does not count", () => {
		const stopped = buildHistoryEvents({ ...base, segments: [segment(1, "working", "2026-12-09T12:00:00Z"), segment(2, "stopped", "2026-12-09T12:30:00Z")] }).find((e) => e.id === "segment:2");
		expect(stopped?.title).toEqual({ key: "workflow.state.terminated" });
		expect(stopped?.detail).toEqual({ key: "workflow.history.stoppedNote" });
		expect(stopped?.type).toBe("state");
	});

	it("shows no row for the states the PR, CI and review rows already tell, and a merged PR as an integration", () => {
		const list = buildHistoryEvents({ ...base, events: [event({ id: "pr:56", type: "pr_state", prState: "merged", prNumber: 56 })], segments: [segment(1, "working", "2026-12-09T12:00:00Z"), segment(2, "in_review", "2026-12-09T12:10:00Z")] });
		expect(list.map((e) => `${e.id}:${e.type}`)).toEqual(["plan:1:plan", "pr:56:integration"]);
	});

	it("keeps only this node's worker segments", () => {
		const list = buildHistoryEvents({ ...base, segments: [segment(1, "working", "2026-12-09T12:00:00Z", "node-41"), segment(2, "mystery", "2026-12-09T12:01:00Z")] });
		expect(list.map((e) => e.id)).toEqual(["plan:2"]);
		expect(segmentLabelKey("mystery")).toBeNull();
	});

	it("reads who caused a prompt, and skips CI changes that say nothing", () => {
		const list = buildHistoryEvents({
			...base,
			events: [
				event({ id: "prompt:3", type: "prompt", role: "correction", origin: "reviewer" }),
				event({ id: "pr:58:ci", type: "pr_ci", ci: "unknown", prNumber: 58 }),
				event({ id: "pr:58:ci2", type: "pr_ci", ci: "failing", prNumber: 58 }),
				event({ id: "file:1", type: "file_read", path: "a.go" }),
				event({ id: "file:2", type: "file_edit", path: "b.go" }),
			],
		});
		expect(list.map((e) => e.id).sort()).toEqual(["file:1", "file:2", "pr:58:ci2", "prompt:3"]);
		expect(list.find((e) => e.id === "prompt:3")).toMatchObject({ title: { key: "workflow.history.prompt.correction" }, detail: { key: "workflow.instructions.origin.reviewer" } });
		expect(list.find((e) => e.id === "pr:58:ci2")?.failed).toBe(true);
	});

	it("folds back-to-back reads into one row with the first names, and keeps a lone read as it is", () => {
		const read = (id: string, path: string, minute: number) => event({ id, type: "file_read", path, at: `2026-12-09T12:0${minute}:00Z` });
		const list = buildHistoryEvents({
			...base,
			events: [read("r1", "internal/auth/oauth.go", 1), read("r2", "internal/auth/session.go", 2), read("r3", "frontend/auth.ts", 3), read("r4", "internal/auth/oauth.go", 4), read("r5", "README.md", 5), event({ id: "e1", type: "file_edit", path: "b.go", at: "2026-12-09T12:06:00Z" }), read("r6", "c.go", 7)],
		});
		expect(list.map((e) => e.id)).toEqual(["reads:r1", "e1", "r6"]);
		expect(list[0]).toMatchObject({ at: "2026-12-09T12:01:00Z", type: "read", title: { key: "workflow.history.readGroup", values: { count: 4 } }, detail: { text: "oauth.go, session.go, auth.ts…" } });
		const sameFile = buildHistoryEvents({ ...base, events: [read("x1", "a.go", 1), read("x2", "a.go", 2)] });
		expect(sameFile.map((e) => e.id)).toEqual(["x1"]);
	});

	it("folds back-to-back commits into «N commits» with the first and last hash", () => {
		const commit = (sha: string, minute: number) => ({ sha, headline: `h ${sha}`, committedAt: `2026-12-09T12:${minute}:00Z` });
		const four = buildHistoryEvents({ ...base, commits: [commit("e41b0a2aa", 10), commit("3f9c1d8bb", 11), commit("b27e6a0cc", 12), commit("9b21d4edd", 13)] });
		expect(four).toEqual([{ id: "commits:commit:e41b0a2aa", at: "2026-12-09T12:10:00Z", type: "commit", title: { key: "workflow.history.commitGroup", values: { count: 4 } }, detail: { text: "e41b0a2 … 9b21d4e" }, monoDetail: true }]);
		const two = buildHistoryEvents({ ...base, commits: [commit("a1f3c9e00", 10), commit("5d2e7b100", 11)] });
		expect(two[0]?.detail).toEqual({ text: "a1f3c9e, 5d2e7b1" });
		const split = buildHistoryEvents({ ...base, commits: [commit("a1f3c9e00", 10), commit("5d2e7b100", 30)], servers: [server({ id: 1, startedAt: "2026-12-09T12:20:00Z", stoppedAt: null })] });
		expect(split.map((e) => e.id)).toEqual(["commit:a1f3c9e00", "server:1:on", "commit:5d2e7b100"]);
	});

	it("ignores a commit without a date and an event without a valid time", () => {
		expect(buildHistoryEvents({ ...base, commits: [{ sha: "abc", headline: "x", committedAt: null }], events: [event({ id: "bad", at: "nope" })] })).toEqual([]);
	});
});

describe("brief rows and corrections", () => {
	it("keeps only the rows that carry text", () => {
		const rows = briefRows({ body: "", criteria: [{ text: " A ", howChecked: "x", status: "" }, { text: "", howChecked: "", status: "" }], plannedFiles: ["f.go"], goal: " Meta ", mayTouch: ["", "a.go"] });
		expect(rows).toEqual({ goal: "Meta", context: "", mayTouch: ["a.go"], mustNotTouch: [], criteria: ["A"], delivery: [] });
		expect(hasBriefRows(rows)).toBe(true);
		expect(hasBriefRows(briefRows({ body: "x", criteria: [], plannedFiles: ["f.go"] }))).toBe(false);
		expect(hasBriefRows(briefRows(undefined))).toBe(false);
	});

	it("strips one pair of backticks only when they wrap the whole item", () => {
		expect(stripCodeTicks("`a/b.go`")).toBe("a/b.go");
		expect(stripCodeTicks("`a` y `b`")).toBe("`a` y `b`");
		expect(stripCodeTicks("a/b.go")).toBe("a/b.go");
	});

	it("splits a list correction into lead-in, items and closing remark, and leaves plain text alone", () => {
		expect(parseCorrectionList("Pidió:\n\n1. Uno\n2) Dos\n   sigue\n\nSube al mismo PR.")).toEqual({ intro: "Pidió:", items: ["Uno", "Dos sigue"], closing: "Sube al mismo PR." });
		expect(parseCorrectionList("- a\n* b")?.items).toEqual(["a", "b"]);
		expect(parseCorrectionList("Solo texto, sin lista.")).toBeNull();
	});
});

describe("queuedEntryFor", () => {
	const entry = (issueNumber: number | undefined) => ({ id: 7, projectId: "p", issueNumber, reason: "capacity" as const, waitingOn: [], position: 1, createdAt: "2026-12-14T09:00:00Z", active: 5, limit: 5 });

	it("finds the queued entry of a node by its sub-issue while it has no worker", () => {
		expect(queuedEntryFor({ subIssue: { number: 41 }, workerSessionId: null } as never, [entry(40), entry(41)])?.issueNumber).toBe(41);
	});

	it("finds none once the node has a worker, or for another sub-issue", () => {
		expect(queuedEntryFor({ subIssue: { number: 41 }, workerSessionId: "w-41" } as never, [entry(41)])).toBeNull();
		expect(queuedEntryFor({ subIssue: { number: 42 }, workerSessionId: null } as never, [entry(41), entry(undefined)])).toBeNull();
	});
});

describe("reviewerFailureView", () => {
	const at = "2026-12-22T10:00:00Z";
	// The daemon's enum, plus whatever a newer daemon might send.
	const reviewer = (failedAttempts: number, reason = "timed_out") => ({ status: "failed" as const, failedAttempts, lastFailure: { reason: reason as "timed_out", at } });

	it("is null without a failed attempt", () => {
		expect(reviewerFailureView({ status: "failed", failedAttempts: 0 })).toBeNull();
		expect(reviewerFailureView(reviewer(0))).toBeNull();
	});

	it.each(["preflight_failed", "launch_failed", "never_started", "exited_during_launch", "turn_ended_without_submit", "process_exited", "timed_out", "daemon_restarted", "cancel_unconfirmed"])("names the known reason %s", (reason) => {
		expect(reviewerFailureView(reviewer(3, reason))).toEqual({ attempts: 3, reasonKey: `workflow.reviewer.failure.reason.${reason}`, at });
	});

	it.each(["", "something_new"])("reads %j as unknown", (reason) => {
		expect(reviewerFailureView(reviewer(1, reason))?.reasonKey).toBe("workflow.reviewer.failure.reason.unknown");
	});

	it.each(["reviewing", "scheduled", "approved", "changes_requested", "no_pr", "cancelled"] as const)("hides an old streak while the reviewer is %s", (status) => {
		expect(reviewerFailureView({ ...reviewer(9), status })).toBeNull();
	});

	it("reads a streak without a last failure as unknown", () => {
		expect(reviewerFailureView({ status: "retrying", failedAttempts: 2 })).toEqual({ attempts: 2, reasonKey: "workflow.reviewer.failure.reason.unknown", at: "" });
	});
});
