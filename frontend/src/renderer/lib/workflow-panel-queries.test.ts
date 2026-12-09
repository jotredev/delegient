import { readFileSync } from "node:fs";
import { join } from "node:path";
import { beforeEach, describe, expect, it, vi } from "vitest";

const { getMock, scmMock, isDev } = vi.hoisted(() => ({ getMock: vi.fn(), scmMock: vi.fn(), isDev: { value: false } }));

vi.mock("./api-client", () => ({ apiClient: { GET: getMock } }));
vi.mock("../hooks/useSessionScmSummary", () => ({ fetchSessionScmSummary: scmMock }));
vi.mock("./is-dev", () => ({
	get IS_DEV() {
		return isDev.value;
	},
}));

import { fetchFirstRequest, fetchWorkerPrs } from "./workflow-panel-queries";

beforeEach(() => {
	getMock.mockReset();
	scmMock.mockReset();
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
		await expect(fetchFirstRequest("worker-41")).resolves.toMatchObject({ text: expect.stringContaining("OAuth") });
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

describe("demo fixture production purity", () => {
	it("imports the panel fixture only behind a literal import.meta.env.DEV check", () => {
		const source = readFileSync(join(__dirname, "workflow-panel-queries.ts"), "utf8");
		expect(source.match(/import\(["'][^"']*dev\/[^"']+["']\)/g)?.length).toBe(2);
		const fn = source.slice(source.indexOf("async function demoPanels"), source.indexOf("/** The first message"));
		expect(fn).toContain("import.meta.env.DEV && IS_DEV");
		expect(source.replace(fn, "")).not.toMatch(/import\(["'][^"']*dev\//);
	});
});
