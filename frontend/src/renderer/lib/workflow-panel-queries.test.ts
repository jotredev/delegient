import { readFileSync } from "node:fs";
import { join } from "node:path";
import { beforeEach, describe, expect, it, vi } from "vitest";

const { getMock, scmMock, historyMock, filesMock, isDev } = vi.hoisted(() => ({ getMock: vi.fn(), scmMock: vi.fn(), historyMock: vi.fn(), filesMock: vi.fn(), isDev: { value: false } }));

vi.mock("./api-client", () => ({ apiClient: { GET: getMock } }));
vi.mock("../hooks/useSessionScmSummary", () => ({ fetchSessionScmSummary: scmMock }));
vi.mock("../hooks/useSessionWorkspaceFiles", () => ({
	isMissingWorkspaceError: (error: { code?: string }) => error.code === "PROJECT_FOLDER_MISSING",
	isWorkspaceNotFoundError: (error: { code?: string }) => error.code === "SESSION_WORKSPACE_NOT_FOUND",
	sessionWorkspaceHistoryQueryOptions: () => ({ queryFn: historyMock }),
	sessionWorkspaceFilesQueryOptions: () => ({ queryFn: filesMock }),
	sessionWorkspaceDiffsQueryOptions: vi.fn(),
}));
vi.mock("./is-dev", () => ({
	get IS_DEV() {
		return isDev.value;
	},
}));

import { fetchDeliveredPrompts, fetchFirstRequest, fetchSessionEvents, fetchSessionServers, fetchSessionSkills, fetchToolCalls, fetchWorkerChanges, fetchWorkerPrFiles, fetchWorkerPrs, fetchWorkflowNodeTime, fetchWorkflowSegments } from "./workflow-panel-queries";

beforeEach(() => {
	getMock.mockReset();
	scmMock.mockReset();
	historyMock.mockReset();
	filesMock.mockReset();
	isDev.value = false;
	localStorage.clear();
});

describe("fetchFirstRequest", () => {
	it("reads the oldest turn of the history, which the daemon lists newest first", async () => {
		getMock
			.mockResolvedValueOnce({ data: { total: 3, offset: 0, turns: [{ userRequest: "newest", at: "t3" }] } })
			.mockResolvedValueOnce({ data: { total: 3, offset: 2, turns: [{ userRequest: "the brief", at: "t1" }] } });
		await expect(fetchFirstRequest("worker-42")).resolves.toEqual({ text: "the brief", at: "t1" });
		expect(getMock.mock.calls[1]?.[1]).toMatchObject({ params: { path: { sessionId: "worker-42" }, query: { limit: 1, offset: 2 } } });
	});

	it("does not ask twice when the history has one turn, and returns null when it is empty", async () => {
		getMock.mockResolvedValueOnce({ data: { total: 1, offset: 0, turns: [{ userRequest: "only", at: "t1" }] } });
		await expect(fetchFirstRequest("w")).resolves.toEqual({ text: "only", at: "t1" });
		expect(getMock).toHaveBeenCalledTimes(1);
		getMock.mockResolvedValueOnce({ data: { total: 0, offset: 0, turns: [] } });
		await expect(fetchFirstRequest("w")).resolves.toBeNull();
	});

	it("throws the daemon's error", async () => {
		getMock.mockResolvedValueOnce({ error: { message: "boom" } });
		await expect(fetchFirstRequest("w")).rejects.toBeTruthy();
	});
});

describe("fetchWorkerPrs", () => {
	it("uses the daemon outside the demo", async () => {
		scmMock.mockResolvedValue({ prs: [{ number: 7 }], linkedPrs: [] });
		await expect(fetchWorkerPrs("worker-41")).resolves.toEqual([{ number: 7 }]);
		expect(scmMock).toHaveBeenCalledWith("worker-41");
	});

	it("uses the demo fixture only in dev with a scenario, and never calls the daemon then", async () => {
		isDev.value = true;
		localStorage.setItem("delegient.dev.workflowDemo", "midflight");
		const prs = await fetchWorkerPrs("worker-41");
		expect(prs[0]?.ci.checks.length).toBeGreaterThan(0);
		await expect(fetchWorkerPrs("worker-42")).resolves.toEqual([]);
		await expect(fetchFirstRequest("worker-41")).resolves.toMatchObject({ text: expect.stringContaining("endpoints") });
		expect(scmMock).not.toHaveBeenCalled();
		expect(getMock).not.toHaveBeenCalled();
	});

	it("ignores the scenario when IS_DEV is off", async () => {
		localStorage.setItem("delegient.dev.workflowDemo", "midflight");
		scmMock.mockResolvedValue({ prs: [], linkedPrs: [] });
		await fetchWorkerPrs("worker-41");
		expect(scmMock).toHaveBeenCalled();
	});
});

describe("fetchWorkerChanges", () => {
	it.each(["SESSION_WORKSPACE_NOT_FOUND", "PROJECT_FOLDER_MISSING"])("answers with no data, not an error, when the daemon says %s", async (code) => {
		historyMock.mockRejectedValue({ code });
		filesMock.mockResolvedValue({});
		await expect(fetchWorkerChanges("worker-41")).resolves.toEqual({ data: null, demo: false });
	});

	it("still throws any other failure", async () => {
		historyMock.mockRejectedValue({ code: "BOOM" });
		filesMock.mockResolvedValue({});
		await expect(fetchWorkerChanges("worker-41")).rejects.toEqual({ code: "BOOM" });
	});

	it("says the worktree is gone for a merged worker in the demo", async () => {
		isDev.value = true;
		localStorage.setItem("delegient.dev.workflowDemo", "midflight");
		await expect(fetchWorkerChanges("worker-41")).resolves.toEqual({ data: null, demo: true });
		await expect(fetchWorkerChanges("worker-43")).resolves.toMatchObject({ demo: true, data: { history: { commits: expect.any(Array) } } });
		expect(historyMock).not.toHaveBeenCalled();
	});
});

describe("fetchWorkerPrFiles", () => {
	it("reads the files and patches from the daemon's pull request route with the PR's url", async () => {
		getMock.mockResolvedValue({ data: { sessionId: "worker-41", files: [{ path: "a.go", status: "modified", additions: 1, deletions: 0, patch: "@@" }], truncated: true } });
		await expect(fetchWorkerPrFiles("worker-41", 56, "https://github.com/acme/app/pull/56")).resolves.toEqual({
			files: [{ path: "a.go", status: "modified", additions: 1, deletions: 0, patch: "@@" }],
			truncated: true,
		});
		expect(getMock).toHaveBeenCalledWith("/api/v1/sessions/{sessionId}/pr/{prNumber}/remote-files", {
			params: { path: { sessionId: "worker-41", prNumber: 56 }, query: { sourceUrl: "https://github.com/acme/app/pull/56" } },
		});
	});

	it("throws the daemon's error", async () => {
		getMock.mockResolvedValue({ error: { message: "SCM unavailable" } });
		await expect(fetchWorkerPrFiles("w", 1, "u")).rejects.toBeTruthy();
	});

	it("reads one node's segments with the daemon's own totals for it", async () => {
		const perNode = { elapsedSeconds: 60, nodeId: "node-43", reworkSeconds: 0, waitSeconds: 0, workSeconds: 60 };
		getMock.mockResolvedValue({ data: { perNode: [{ ...perNode, nodeId: "node-41" }, perNode], segments: [{ id: 1, nodeId: "node-41" }, { id: 2, nodeId: "node-43" }], serverNow: "2026-12-10T10:00:00Z" } });
		await expect(fetchWorkflowNodeTime("plan-1", "node-43")).resolves.toEqual({ perNode, segments: [{ id: 2, nodeId: "node-43" }], serverNow: "2026-12-10T10:00:00Z" });
		getMock.mockResolvedValue({ data: { perNode: [], segments: [], serverNow: "t" } });
		expect((await fetchWorkflowNodeTime("plan-1", "node-9")).perNode).toBeNull();
	});

	it("uses the demo fixture in dev and never calls the daemon", async () => {
		isDev.value = true;
		localStorage.setItem("delegient.dev.workflowDemo", "midflight");
		const result = await fetchWorkerPrFiles("worker-41", 56, "u");
		expect(result.files.map((file) => file.path)).toContain("backend/internal/auth/oauth.go");
		expect(getMock).not.toHaveBeenCalled();
	});
});

describe("the Instrucciones, Actividad and Historial reads", () => {
	it("reads the prompts delivered to a session, and throws the daemon's error", async () => {
		getMock.mockResolvedValueOnce({ data: { prompts: [{ id: 1, role: "task", text: "x" }] } });
		await expect(fetchDeliveredPrompts("worker-43")).resolves.toEqual([{ id: 1, role: "task", text: "x" }]);
		expect(getMock).toHaveBeenCalledWith("/api/v1/sessions/{sessionId}/delivered-prompts", { params: { path: { sessionId: "worker-43" } } });
		getMock.mockResolvedValueOnce({ error: { message: "boom" } });
		await expect(fetchDeliveredPrompts("worker-43")).rejects.toBeTruthy();
	});

	it("pages tool calls by kind and cursor, leaving the cursor out of the first page", async () => {
		getMock.mockResolvedValue({ data: { toolCalls: [{ id: "c" }] } });
		await fetchToolCalls("worker-43", "command");
		expect(getMock).toHaveBeenLastCalledWith("/api/v1/sessions/{sessionId}/tool-calls", { params: { path: { sessionId: "worker-43" }, query: { kind: "command", limit: 50 } } });
		await fetchToolCalls("worker-43", "skill", "2026-12-09T12:00:00Z", 200);
		expect(getMock).toHaveBeenLastCalledWith("/api/v1/sessions/{sessionId}/tool-calls", { params: { path: { sessionId: "worker-43" }, query: { kind: "skill", limit: 200, before: "2026-12-09T12:00:00Z" } } });
	});

	it("reads servers, the skill catalog and the merged timeline", async () => {
		getMock.mockResolvedValueOnce({ data: { servers: [{ id: 1 }] } });
		await expect(fetchSessionServers("w")).resolves.toEqual([{ id: 1 }]);
		getMock.mockResolvedValueOnce({ data: { skills: [{ name: "tdd" }] } });
		await expect(fetchSessionSkills("w")).resolves.toEqual([{ name: "tdd" }]);
		getMock.mockResolvedValueOnce({ data: { currentFile: null, events: [{ id: "e" }], serverNow: "t" } });
		await expect(fetchSessionEvents("w")).resolves.toMatchObject({ events: [{ id: "e" }] });
		expect(getMock).toHaveBeenLastCalledWith("/api/v1/sessions/{sessionId}/events", { params: { path: { sessionId: "w" }, query: { limit: 500 } } });
	});

	it("keeps only the node's segments from the plan's time", async () => {
		getMock.mockResolvedValue({ data: { segments: [{ id: 1, nodeId: "node-41" }, { id: 2, nodeId: "node-43" }] } });
		await expect(fetchWorkflowSegments("plan-1", "node-43")).resolves.toEqual([{ id: 2, nodeId: "node-43" }]);
		expect(getMock).toHaveBeenLastCalledWith("/api/v1/workflow-plans/{planId}/time", { params: { path: { planId: "plan-1" } } });
	});

	it("uses the demo fixture in dev and never calls the daemon", async () => {
		isDev.value = true;
		localStorage.setItem("delegient.dev.workflowDemo", "midflight");
		expect((await fetchDeliveredPrompts("worker-43")).map((p) => p.role)).toEqual(["system", "task", "correction", "correction"]);
		expect((await fetchToolCalls("worker-43", "mcp")).length).toBeGreaterThan(0);
		expect((await fetchSessionServers("worker-42"))[0]?.running).toBe(true);
		expect((await fetchSessionSkills("worker-42")).length).toBeGreaterThan(0);
		expect((await fetchSessionEvents("worker-42")).currentFile?.path).toContain("SignIn.tsx");
		expect((await fetchWorkflowSegments("p", "node-42")).some((segment) => segment.state === "stopped")).toBe(true);
		const time = await fetchWorkflowNodeTime("p", "node-42");
		expect(time.perNode?.workSeconds).toBe((25 + 20) * 60);
		expect(time.segments.some((segment) => segment.state === "stopped")).toBe(true);
		expect(getMock).not.toHaveBeenCalled();
	});
});

describe("demo fixture production purity", () => {
	it("imports the panel fixture only behind a literal import.meta.env.DEV check", () => {
		const source = readFileSync(join(__dirname, "workflow-panel-queries.ts"), "utf8");
		expect(source.match(/import\(["'][^"']*dev\/[^"']+["']\)/g)?.length).toBe(2);
		const fn = source.slice(source.indexOf("async function demoPanels"), source.indexOf("/** The first message"));
		expect(fn).toContain("import.meta.env.DEV && IS_DEV");
		expect(source.replace(fn, "")).not.toMatch(/import\(["'][^"']*dev\//);
	});
});
