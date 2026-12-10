import { describe, expect, it } from "vitest";
import { demoChanges, demoFileDiff, demoFirstRequest, demoPrFiles, demoWorkerPrs, demoWorkspaceGone } from "./workflow-demo-panels";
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
});
