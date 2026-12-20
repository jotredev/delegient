import { describe, expect, it, vi } from "vitest";
import type { SelectedRepo } from "../components/GitHubRepoList";
import { runCloneBatch, sameFolderConflicts, type CloneBatchStepResult } from "./clone-batch";

const repo = (owner: string, name: string): SelectedRepo => ({
	url: `https://github.com/${owner}/${name}.git`,
	fullName: `${owner}/${name}`,
});

const created: CloneBatchStepResult = { status: "created" };

describe("runCloneBatch", () => {
	it("clones each repository in order", async () => {
		const repos = [repo("a", "one"), repo("a", "two"), repo("a", "three")];
		const step = vi.fn(async () => created);
		const onProgress = vi.fn();
		const out = await runCloneBatch(repos, step, { signal: new AbortController().signal, onProgress });
		expect(out.map((o) => o.status)).toEqual(["created", "created", "created"]);
		expect(out.map((o) => o.repo)).toEqual(repos);
		expect(onProgress.mock.calls.map((c) => [c[0], c[1]])).toEqual([[1, 3], [2, 3], [3, 3]]);
		expect(onProgress.mock.calls[1]?.[2]).toBe(repos[1]);
	});

	it("keeps going after a failure", async () => {
		const repos = [repo("a", "one"), repo("a", "two"), repo("a", "three")];
		const step = vi.fn(async (r: SelectedRepo): Promise<CloneBatchStepResult> => {
			if (r === repos[1]) throw new Error("auth failed");
			return created;
		});
		const out = await runCloneBatch(repos, step, { signal: new AbortController().signal, onProgress: vi.fn() });
		expect(out[0]?.status).toBe("created");
		expect(out[1]).toEqual({ repo: repos[1], status: "needs_attention", path: null, message: "auth failed" });
		expect(out[2]?.status).toBe("created");
	});

	it("skips a repository that lands in the same folder", async () => {
		const repos = [repo("a", "api"), repo("b", "API")];
		const step = vi.fn(async () => created);
		const onProgress = vi.fn();
		const out = await runCloneBatch(repos, step, { signal: new AbortController().signal, onProgress });
		expect(out[0]?.status).toBe("created");
		expect(out[1]).toEqual({ repo: repos[1], status: "skipped", reason: "same_folder" });
		expect(step).toHaveBeenCalledTimes(1);
		expect(onProgress).toHaveBeenCalledTimes(1);
		expect(onProgress.mock.calls[0]?.[1]).toBe(1);
	});

	it("stops after cancel", async () => {
		const repos = [repo("a", "one"), repo("a", "two"), repo("a", "three")];
		const controller = new AbortController();
		const step = vi.fn(async (r: SelectedRepo, signal: AbortSignal): Promise<CloneBatchStepResult> => {
			if (r === repos[1]) {
				controller.abort();
				expect(signal.aborted).toBe(true);
				return { status: "needs_attention", path: "/tmp/two", message: "cancelled" };
			}
			return created;
		});
		const out = await runCloneBatch(repos, step, { signal: controller.signal, onProgress: vi.fn() });
		expect(out[0]?.status).toBe("created");
		expect(out[1]).toEqual({ repo: repos[1], status: "needs_attention", path: "/tmp/two", message: "cancelled" });
		expect(out[2]).toEqual({ repo: repos[2], status: "skipped", reason: "cancelled" });
		expect(step).toHaveBeenCalledTimes(2);
	});
});

describe("sameFolderConflicts", () => {
	it("flags later repos whose folder repeats, ignoring unparseable urls", () => {
		const repos = [repo("a", "api"), repo("b", "Api"), { url: "not a url", fullName: null }, { url: "not a url", fullName: null }];
		expect([...sameFolderConflicts(repos)]).toEqual([repos[1]!.url]);
	});
});
