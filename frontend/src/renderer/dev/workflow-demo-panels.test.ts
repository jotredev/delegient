import { describe, expect, it } from "vitest";
import { demoNodeMetrics, demoNodeTime, demoChanges, demoDeliveredPrompts, demoEvents, demoFileDiff, demoFirstRequest, demoPrFiles, demoSegments, demoServers, demoToolCalls, demoWorkerPrs, demoWorkspaceGone } from "./workflow-demo-panels";
import { workflowDemoPlan } from "./workflow-demo-fixture";

describe("workflow demo panels fixture", () => {
	it("has a pull request exactly for the workers whose plan node has one", () => {
		for (const scenario of ["created", "midflight", "done"] as const) {
			for (const node of workflowDemoPlan(scenario, "s").nodes) {
				const prs = demoWorkerPrs(scenario, node.workerSessionId ?? "none", Date.now());
				expect(prs.length > 0, `${scenario} #${node.subIssue.number}`).toBe(node.pr !== null);
				if (node.pr) expect(prs[0]?.number).toBe(node.pr.number);
			}
		}
	});

	it("gives a started worker its first request and a worker that never ran none", () => {
		expect(demoFirstRequest("midflight", "worker-42", 0)?.text).toContain("Google");
		expect(demoFirstRequest("created", "worker-42", 0)).toBeNull();
		expect(demoFirstRequest("midflight", "nobody", 0)).toBeNull();
	});

	it("gives every state of the changes tab to worker #43: commits, uncommitted work, a deleted file and threads", () => {
		const { history, manifest } = demoChanges("midflight", "worker-43", Date.now());
		expect(history.commits).toHaveLength(3);
		expect(manifest.sections.uncommitted?.map((file) => file.status)).toEqual(["deleted", "added"]);
		expect(manifest.files.map((file) => file.path)).toContain("backend/internal/auth/session_store.go");
		expect(manifest.summary.files).toBe(manifest.files.length);
		const threads = demoWorkerPrs("midflight", "worker-43", Date.now())[0]?.threads ?? [];
		expect(threads.map((thread) => [thread.line, thread.resolved])).toEqual([[25, false], [90, true]]);
	});

	it("has a patch for every listed file, and none for a worker that never started", () => {
		const { manifest } = demoChanges("midflight", "worker-43", Date.now());
		for (const file of manifest.files) expect(demoFileDiff("midflight", "worker-43", file.path).patch).toContain(`+++ b/${file.path}`);
		expect(demoChanges("created", "worker-44", Date.now()).manifest.files).toEqual([]);
		expect(demoChanges("midflight", "worker-44", Date.now()).history.commits).toEqual([]);
	});

	it("has a finished worker whose worktree is gone but whose pull request still has its files and patches", () => {
		expect(demoWorkspaceGone("midflight", "worker-41")).toBe(true);
		for (const id of ["worker-42", "worker-43", "worker-44", "nobody"]) expect(demoWorkspaceGone("midflight", id), id).toBe(false);
		expect(demoWorkspaceGone("created", "worker-41")).toBe(false);
		expect(demoWorkspaceGone("done", "worker-43")).toBe(true);
		const { files } = demoPrFiles("midflight", "worker-41");
		expect(files.map((file) => file.path)).toEqual(["backend/internal/auth/oauth.go", "backend/internal/httpd/controllers/auth.go", "backend/internal/auth/oauth_test.go"]);
		for (const file of files) expect(file.patch).toContain(`+++ b/${file.path}`);
	});

	it("keeps uncommitted work out of the pull request's files", () => {
		const paths = demoPrFiles("midflight", "worker-43").files.map((file) => file.path);
		expect(paths).not.toContain("backend/internal/auth/old_token.go");
		expect(paths).toContain("backend/internal/auth/session_store.go");
	});

	it("gives #43 its rules, its task and two later corrections from different people", () => {
		const prompts = demoDeliveredPrompts("midflight", "worker-43", Date.now());
		expect(prompts.map((p) => [p.role, p.origin])).toEqual([["system", "delegient"], ["task", "orchestrator"], ["correction", "orchestrator"], ["correction", "person"]]);
		expect(demoDeliveredPrompts("midflight", "worker-44", Date.now())).toEqual([]);
		expect(demoDeliveredPrompts("created", "worker-43", Date.now())).toEqual([]);
	});

	it("pages tool calls newest first, honouring the cursor and the page size", () => {
		const now = Date.now();
		const all = demoToolCalls("midflight", "worker-42", now, "command", undefined, 50);
		expect(all.map((c) => c.command)).toEqual(["npm run frontend:typecheck", "npm run dev:web", "npm run frontend:typecheck", "npm run lint"]);
		expect(demoToolCalls("midflight", "worker-42", now, "command", undefined, 2)).toHaveLength(2);
		const older = demoToolCalls("midflight", "worker-42", now, "command", all[1]?.startedAt, 50);
		expect(older.map((c) => c.id)).toEqual(all.slice(2).map((c) => c.id));
	});

	it("has a running command, a failed one, a server and an agent summary in the right places", () => {
		const now = Date.now();
		const commands = demoToolCalls("midflight", "worker-42", now, "command", undefined, 50);
		expect(commands[0]).toMatchObject({ endedAt: null, exitCode: null });
		expect(commands.find((c) => c.failed)).toMatchObject({ exitCode: 2, category: "typecheck" });
		expect(demoServers("midflight", "worker-42", now)[0]).toMatchObject({ running: true, stoppedAt: null });
		expect(demoServers("midflight", "worker-43", now)[0]).toMatchObject({ running: false });
		expect(demoToolCalls("midflight", "worker-43", now, "command", undefined, 50).some((c) => c.summary !== "")).toBe(true);
	});

	it("builds the merged timeline newest first, with the file being edited and the reviewer's round", () => {
		const now = Date.now();
		const live = demoEvents("midflight", "worker-42", now);
		expect(live.currentFile).toMatchObject({ action: "edit" });
		expect(live.events.map((e) => Date.parse(e.at))).toEqual([...live.events.map((e) => Date.parse(e.at))].sort((a, b) => b - a));
		const types = new Set(demoEvents("midflight", "worker-41", now).events.map((e) => e.type));
		for (const type of ["command", "skill", "mcp", "file_read", "file_edit", "prompt", "review", "pr_state", "pr_ci"]) expect(types.has(type as never), type).toBe(true);
		expect(demoEvents("midflight", "worker-41", now).currentFile).toBeNull();
		expect(demoEvents("created", "worker-42", now)).toMatchObject({ currentFile: null, events: [] });
	});

	it("has the stopped segment on #42 and closes every segment once the plan is done", () => {
		const now = Date.now();
		const segments = demoSegments("midflight", "node-42", now);
		expect(segments.map((s) => s.state)).toEqual(["queued", "working", "stopped", "working"]);
		expect(segments.at(-1)?.endedAt).toBeNull();
		expect(new Set(segments.map((s) => s.id)).size).toBe(segments.length);
		expect(demoSegments("done", "node-42", now).every((s) => s.endedAt !== null)).toBe(true);
		expect(demoSegments("created", "node-42", now)).toEqual([]);
	});

	it("gives the demo workers realistic time and usage: a stopped gap on #42, an overrun on #43, nothing yet on #44", () => {
		const now = Date.now();
		const forty2 = demoNodeTime("midflight", "node-42", now);
		expect(forty2.segments.map((segment) => segment.state)).toEqual(["queued", "working", "stopped", "working"]);
		expect(forty2.perNode?.workSeconds).toBe(45 * 60);
		const plan = workflowDemoPlan("midflight", "s");
		const node = (n: number) => plan.nodes.find((candidate) => candidate.subIssue.number === n) as (typeof plan.nodes)[number];
		expect(node(43).timing.overrun).toBe(true);
		expect(node(43).timing.reworkSeconds).toBeGreaterThan(0);
		expect(node(43).usage).toMatchObject({ available: true, costKind: "reported" });
		expect(node(42).usage.costKind).toBe("calculated");
		expect(node(44).usage.available).toBe(false);
		expect(node(44).estimateSeconds).toBe(30 * 60);
		expect(demoNodeMetrics(99, "working", now)).toBeNull();
	});

	it("shows no time or usage before a plan has started", () => {
		for (const node of workflowDemoPlan("created", "s").nodes) expect(node.usage.available).toBe(false);
	});
});
