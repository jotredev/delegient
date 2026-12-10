import { describe, expect, it } from "vitest";
import { workflowDemoPlan } from "../dev/workflow-demo-fixture";
import type { WorkflowNode } from "./workflow-graph";
import { parseUnifiedDiff } from "./diff-parser";
import { type ChangesData, chooseChangesSource, filesFor, firstChangedLine, integrationGate, orderAmongWorkers, prFilesToSummaries, resolveSelectedPath, selectionTotals, summarizeChecks, threadsToLineComments, unblockedBy, uncommittedSummary } from "./workflow-panel-model";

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
