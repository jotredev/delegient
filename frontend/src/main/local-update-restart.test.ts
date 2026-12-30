// @vitest-environment node
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, statSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { requestDesktopShutdown } from "./desktop-shutdown";
import {
	createLocalUpdateRestart,
	LOCAL_UPDATE_RESTART_FILE,
	LOCAL_UPDATE_RESTART_FLAG,
	parseLocalUpdateRestart,
} from "./local-update-restart";

const id = "0f8b6f0e-3c58-4a1d-9a5c-1d2e3f405162";
const argv = (value: string) => ["/Applications/Delegient.app/Contents/MacOS/Delegient", `${LOCAL_UPDATE_RESTART_FLAG}${value}`];

let stateDir: string;
beforeEach(() => {
	stateDir = mkdtempSync(path.join(tmpdir(), "delegient-restart-"));
});
afterEach(() => rmSync(stateDir, { recursive: true, force: true }));

const status = () => JSON.parse(readFileSync(path.join(stateDir, LOCAL_UPDATE_RESTART_FILE), "utf8"));

function setup() {
	const quitKeepingAgents = vi.fn();
	const restart = createLocalUpdateRestart({
		stateDir: () => stateDir,
		now: () => 1000,
		quitKeepingAgents,
		log: vi.fn(),
	});
	return { restart, quitKeepingAgents };
}

describe("parseLocalUpdateRestart", () => {
	it("accepts a current request only", () => {
		expect(parseLocalUpdateRestart(argv(`${id}:2000`), 1000)).toBe(id);
		expect(parseLocalUpdateRestart(argv(`${id}:999`), 1000)).toBeUndefined();
		expect(parseLocalUpdateRestart(argv("../../x:2000"), 1000)).toBeUndefined();
		expect(parseLocalUpdateRestart(argv(id), 1000)).toBeUndefined();
		expect(parseLocalUpdateRestart(["ao-app://callback"], 1000)).toBeUndefined();
	});
});

describe("createLocalUpdateRestart", () => {
	it("answers and quits keeping agents", () => {
		const { restart, quitKeepingAgents } = setup();
		expect(restart.handleSecondInstance(argv(`${id}:2000`))).toBe(true);
		expect(status()).toEqual({ id, status: "accepted" });
		expect(statSync(path.join(stateDir, LOCAL_UPDATE_RESTART_FILE)).mode & 0o077).toBe(0);
		expect(quitKeepingAgents).toHaveBeenCalledOnce();
	});

	it("ignores other second instances and stale requests", () => {
		const { restart, quitKeepingAgents } = setup();
		expect(restart.handleSecondInstance(["/Users/me/project"])).toBe(false);
		expect(restart.handleSecondInstance(argv(`${id}:1`))).toBe(true);
		expect(quitKeepingAgents).not.toHaveBeenCalled();
	});

	it("reports a cancelled quit once", () => {
		const { restart } = setup();
		expect(restart.cancel()).toBe(false);
		restart.handleSecondInstance(argv(`${id}:2000`));
		expect(restart.cancel()).toBe(true);
		expect(status()).toEqual({ id, status: "cancelled" });
		expect(restart.cancel()).toBe(false);
	});

	it("confirms only a quit that goes through", () => {
		const { restart } = setup();
		restart.confirmQuit();
		restart.handleSecondInstance(argv(`${id}:2000`));
		restart.confirmQuit();
		expect(status()).toEqual({ id, status: "quitting" });
	});

	it("says it is asking only while the draft dialog is open", () => {
		const { restart } = setup();
		restart.handleSecondInstance(argv(`${id}:2000`));
		const choice = restart.askAboutDraft(() => {
			expect(status()).toEqual({ id, status: "asking" });
			return 1;
		});
		expect(choice).toBe(1);
		expect(status()).toEqual({ id, status: "accepted" });
	});

	it("leaves a quit without a restart request to its dialog", () => {
		const { restart } = setup();
		expect(restart.askAboutDraft(() => 1)).toBe(1);
		expect(existsSync(path.join(stateDir, LOCAL_UPDATE_RESTART_FILE))).toBe(false);
	});

	it("stays when it cannot tell the script it is asking", () => {
		const { restart } = setup();
		restart.handleSecondInstance(argv(`${id}:2000`));
		mkdirSync(path.join(stateDir, `${LOCAL_UPDATE_RESTART_FILE}.tmp-${process.pid}`));
		const show = vi.fn(() => 1);
		expect(restart.askAboutDraft(show)).toBe(0);
		expect(show).not.toHaveBeenCalled();
	});

	it("lets the installer give up when cleanup stalls after the draft is confirmed", async () => {
		// The script is plain JavaScript without types.
		const script = new URL("../../../scripts/install-local-app.mjs", import.meta.url).href;
		const { quitForUpdate } = await import(/* @vite-ignore */ script);
		let time = 1000;
		const restart = createLocalUpdateRestart({
			stateDir: () => stateDir,
			now: () => time,
			// Leave is chosen, and then will-quit never fires.
			quitKeepingAgents: () => void restart.askAboutDraft(() => 1),
			log: vi.fn(),
		});
		const io = {
			stateDir,
			ps: () => "1 501 /a/Delegient.app/Contents/MacOS/delegient",
			request: (_bundle: string, argument: string) => restart.handleSecondInstance([argument]),
			open: vi.fn(),
			now: () => time,
			sleep: async (ms: number) => {
				time += ms;
				if (time > 60 * 60_000) throw new Error("still waiting after an hour");
			},
			log: vi.fn(),
			fs: { remove: (target: string) => rmSync(target, { force: true }) },
		};
		await expect(quitForUpdate("/a/Delegient.app", io)).rejects.toThrow("did not quit");
	});

	it("never confirms a cancelled quit, and withdraws its answer when the cancellation cannot be written", () => {
		const { restart } = setup();
		restart.handleSecondInstance(argv(`${id}:2000`));
		// A directory where the temporary file goes makes the write fail.
		const blocker = path.join(stateDir, `${LOCAL_UPDATE_RESTART_FILE}.tmp-${process.pid}`);
		mkdirSync(blocker);
		restart.cancel();
		rmSync(blocker, { recursive: true });
		restart.confirmQuit();
		expect(existsSync(path.join(stateDir, LOCAL_UPDATE_RESTART_FILE))).toBe(false);
	});

	it("does not quit when accepting took past the deadline", () => {
		const quitKeepingAgents = vi.fn();
		const times = [1000, 3000];
		const restart = createLocalUpdateRestart({ stateDir: () => stateDir, now: () => times.shift() ?? 3000, quitKeepingAgents, log: vi.fn() });
		restart.handleSecondInstance(argv(`${id}:2000`));
		expect(quitKeepingAgents).not.toHaveBeenCalled();
		expect(status()).toEqual({ id, status: "cancelled" });
	});

	it("shuts the daemon down with stopAgents false, while a manual quit still stops agents", async () => {
		let preserve = false;
		const restart = createLocalUpdateRestart({
			stateDir: () => stateDir,
			now: () => 1000,
			quitKeepingAgents: () => {
				preserve = true;
			},
			log: vi.fn(),
		});
		const requestShutdown = vi.fn(async () => ({ ok: true, status: 202 }));
		const shutdown = () =>
			requestDesktopShutdown({
				keepAlive: false,
				appRunId: "run",
				status: { state: "ready", port: 3001 },
				preserveAgents: () => preserve,
				readRunInfo: async () => ({ pid: 1, port: 3001, startedAtMs: 0, owner: "app" as const, appRunId: "run" }),
				requestShutdown,
			});

		await shutdown();
		expect(requestShutdown).toHaveBeenLastCalledWith(3001, { stopAgents: true, appRunId: "run" });
		restart.handleSecondInstance(argv(`${id}:2000`));
		await shutdown();
		expect(requestShutdown).toHaveBeenLastCalledWith(3001, { stopAgents: false, appRunId: "run" });
	});
});
