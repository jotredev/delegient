import { describe, expect, it, vi } from "vitest";
import { APP_LOCALES } from "../shared/ui-locale";
import { confirmQuitWithWorkers, quitWorkersCopy, quitWorkersDialog, summarizeWorkingWorkers, type QuitSessionFacts, type QuitWorkersCopy } from "./quit-workers";

const orchestrator: QuitSessionFacts = { kind: "orchestrator", projectId: "p", status: "idle" };
const worker = (over: Partial<QuitSessionFacts> = {}): QuitSessionFacts => ({ kind: "worker", projectId: "p", status: "working", ...over });

describe("summarizeWorkingWorkers", () => {
	it("counts only working workers of a project with a live orchestrator", () => {
		const summary = summarizeWorkingWorkers([
			orchestrator,
			worker({ issueId: "30" }),
			worker({ issueId: "jotredev/delegient#29" }),
			worker({ issueId: "30" }),
			worker({ status: "idle" }),
			worker({ status: "exited" }),
			worker({ isTerminated: true }),
			worker({ projectId: "other" }),
			{ kind: "orchestrator", projectId: "p", status: "working" },
		]);
		expect(summary).toEqual({ count: 3, issues: ["#29", "#30"] });
	});

	it("is empty without an orchestrator, so the person's own tasks never warn", () => {
		expect(summarizeWorkingWorkers([worker(), worker()])).toEqual({ count: 0, issues: [] });
		expect(summarizeWorkingWorkers([{ ...orchestrator, isTerminated: true }, worker()])).toEqual({ count: 0, issues: [] });
	});

	it("keeps the count when a working worker has no issue", () => {
		expect(summarizeWorkingWorkers([orchestrator, worker()])).toEqual({ count: 1, issues: [] });
	});
});

const copy: QuitWorkersCopy = { title: "t", message: "m", detail: "d", confirm: "Quit", cancel: "Cancel" };

describe("confirmQuitWithWorkers", () => {
	const run = (sessions: QuitSessionFacts[] | null | Error, response = 0) => {
		const showMessageBox = vi.fn(async () => ({ response }));
		const copyFor = vi.fn(() => copy);
		const result = confirmQuitWithWorkers({
			readSessions: async () => {
				if (sessions instanceof Error) throw sessions;
				return sessions;
			},
			copyFor,
			showMessageBox,
		});
		return { result, showMessageBox, copyFor };
	};

	it("quits without asking when nobody is working", async () => {
		const { result, showMessageBox } = run([orchestrator, worker({ status: "idle" })]);
		await expect(result).resolves.toBe(true);
		expect(showMessageBox).not.toHaveBeenCalled();
	});

	it("never traps the person when the sessions cannot be read", async () => {
		await expect(run(null).result).resolves.toBe(true);
		await expect(run(new Error("daemon down")).result).resolves.toBe(true);
	});

	it("asks with the count and issues, and cancel keeps the app open", async () => {
		const { result, showMessageBox, copyFor } = run([orchestrator, worker({ issueId: "29" }), worker({ issueId: "29" })], 0);
		await expect(result).resolves.toBe(false);
		expect(copyFor).toHaveBeenCalledWith({ count: 2, issues: ["#29"] });
		expect(showMessageBox).toHaveBeenCalledOnce();
	});

	it("proceeds only when the person confirms", async () => {
		await expect(run([orchestrator, worker()], 1).result).resolves.toBe(true);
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
