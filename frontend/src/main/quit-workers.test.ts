import { describe, expect, it, vi } from "vitest";
import { APP_LOCALES } from "../shared/ui-locale";
import { confirmQuitWithWorkers, quitWorkersCopy, quitWorkersDialog, summarizeWorkingWorkers, type QuitPlanFacts, type QuitSessionFacts, type QuitWorkersCopy } from "./quit-workers";

const worker = (id: string, over: Partial<QuitSessionFacts> = {}): QuitSessionFacts => ({ id, kind: "worker", projectId: "p", status: "working", ...over });
const plan = (issue: number, workers: string[], status = "running"): QuitPlanFacts => ({ status, issue: { number: issue }, nodes: workers.map((workerSessionId) => ({ workerSessionId })) });

describe("summarizeWorkingWorkers", () => {
	it("counts only working workers of an active plan and names the parent issue", () => {
		const summary = summarizeWorkingWorkers(
			[
				worker("w1"),
				worker("w2"),
				worker("w3", { status: "idle" }),
				worker("w4", { status: "exited" }),
				worker("w5", { isTerminated: true }),
				worker("solo"),
				{ id: "orch", kind: "orchestrator", projectId: "p", status: "working" },
			],
			[plan(19, ["w1", "w2", "w3", "w4", "w5"])],
		);
		expect(summary).toEqual({ count: 2, issues: ["#19"] });
	});

	it("lists every parent issue when several plans are active, ignoring finished plans", () => {
		const summary = summarizeWorkingWorkers(
			[worker("a"), worker("b"), worker("c")],
			[plan(50, ["b"]), plan(19, ["a"]), plan(7, ["c"], "integrated")],
		);
		expect(summary).toEqual({ count: 2, issues: ["#19", "#50"] });
	});

	it("is empty for sessions no plan owns, so the person's own tasks never warn", () => {
		expect(summarizeWorkingWorkers([worker("a"), worker("b")], [])).toEqual({ count: 0, issues: [] });
		expect(summarizeWorkingWorkers([worker("a")], [plan(19, ["other"])])).toEqual({ count: 0, issues: [] });
	});

	it("keeps the count when a plan has no parent issue number", () => {
		expect(summarizeWorkingWorkers([worker("a")], [{ status: "running", issue: null, nodes: [{ workerSessionId: "a" }] }])).toEqual({ count: 1, issues: [] });
	});
});

const copy: QuitWorkersCopy = { title: "t", message: "m", detail: "d", confirm: "Quit", cancel: "Cancel" };

describe("confirmQuitWithWorkers", () => {
	const run = (sessions: QuitSessionFacts[] | null | Error, plans: QuitPlanFacts[] | null | Error, response = 0) => {
		const showMessageBox = vi.fn(async () => ({ response }));
		const copyFor = vi.fn(() => copy);
		const readPlans = vi.fn(async () => {
			if (plans instanceof Error) throw plans;
			return plans;
		});
		const result = confirmQuitWithWorkers({
			readSessions: async () => {
				if (sessions instanceof Error) throw sessions;
				return sessions;
			},
			readPlans,
			copyFor,
			showMessageBox,
		});
		return { result, showMessageBox, copyFor, readPlans };
	};

	it("quits without asking when nobody is working", async () => {
		const { result, showMessageBox, readPlans } = run([worker("a", { status: "idle" })], []);
		await expect(result).resolves.toBe(true);
		expect(showMessageBox).not.toHaveBeenCalled();
		expect(readPlans).not.toHaveBeenCalled();
	});

	it("never traps the person when the sessions or plans cannot be read", async () => {
		await expect(run(null, []).result).resolves.toBe(true);
		await expect(run(new Error("daemon down"), []).result).resolves.toBe(true);
		await expect(run([worker("a")], null).result).resolves.toBe(true);
		await expect(run([worker("a")], new Error("daemon down")).result).resolves.toBe(true);
	});

	it("asks with the count and the parent issue, and cancel keeps the app open", async () => {
		const { result, showMessageBox, copyFor, readPlans } = run([worker("a"), worker("b")], [plan(19, ["a", "b"])], 0);
		await expect(result).resolves.toBe(false);
		expect(readPlans).toHaveBeenCalledWith(["p"]);
		expect(copyFor).toHaveBeenCalledWith({ count: 2, issues: ["#19"] });
		expect(showMessageBox).toHaveBeenCalledOnce();
	});

	it("proceeds only when the person confirms, and never asks about the person's own tasks", async () => {
		await expect(run([worker("a")], [plan(19, ["a"])], 1).result).resolves.toBe(true);
		const own = run([worker("a")], [], 0);
		await expect(own.result).resolves.toBe(true);
		expect(own.showMessageBox).not.toHaveBeenCalled();
	});
});

describe("quitWorkersDialog", () => {
	it("defaults to Cancel and treats Escape as Cancel", () => {
		const dialog = quitWorkersDialog(copy);
		expect(dialog.buttons).toEqual(["Cancel", "Quit"]);
		expect(dialog.defaultId).toBe(0);
		expect(dialog.cancelId).toBe(0);
		expect(dialog.type).toBe("warning");
	});
});

describe("quitWorkersCopy", () => {
	it("says how many workers stop and on which issue, in Spanish and English", () => {
		expect(quitWorkersCopy("es", { count: 2, issues: ["#29"] }).message).toBe("Hay 2 workers trabajando en el #29; si sales, se detendrán.");
		expect(quitWorkersCopy("es", { count: 1, issues: ["#29"] }).message).toBe("Hay 1 worker trabajando en el #29; si sales, se detendrá.");
		expect(quitWorkersCopy("en", { count: 3, issues: ["#29", "#30"] }).message).toBe("There are 3 workers working on #29, #30; if you quit, they will stop.");
		expect(quitWorkersCopy("en", { count: 1, issues: [] }).message).toBe("There is 1 worker working; if you quit, it will stop.");
	});

	it.each(APP_LOCALES)("has complete copy with no unfilled placeholders for %s", (locale) => {
		for (const working of [{ count: 1, issues: ["#7"] }, { count: 5, issues: [] }, { count: 22, issues: ["#7", "#8"] }]) {
			const copy = quitWorkersCopy(locale, working);
			for (const text of Object.values(copy)) {
				expect(text.length).toBeGreaterThan(0);
				expect(text).not.toMatch(/\{\{/);
			}
		}
	});
});
