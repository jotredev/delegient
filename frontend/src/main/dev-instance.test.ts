// @vitest-environment node
import { execFile } from "node:child_process";
import { mkdirSync, mkdtempSync, readFileSync, realpathSync, rmSync, writeFileSync } from "node:fs";
import net from "node:net";
import os from "node:os";
import path from "node:path";
import { promisify } from "node:util";
import ts from "typescript";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { applyDevInstance, claimDevPort } from "./dev-instance";

let root: string;
let home: string;

beforeEach(() => {
	root = realpathSync(mkdtempSync(path.join(os.tmpdir(), "dev-instance-")));
	home = path.join(root, "home");
	mkdirSync(home);
});
afterEach(() => rmSync(root, { recursive: true, force: true }));

function checkout(name: string, linked: boolean): string {
	const dir = path.join(root, name);
	mkdirSync(path.join(dir, "frontend"), { recursive: true });
	if (linked) writeFileSync(path.join(dir, ".git"), "gitdir: elsewhere\n");
	else mkdirSync(path.join(dir, ".git"));
	return path.join(dir, "frontend");
}

const installed = () => ({
	DELEGIENT_DATA_DIR: path.join(home, ".delegient", "data"),
	DELEGIENT_RUN_FILE: path.join(home, ".delegient", "running.json"),
	DELEGIENT_PORT: "3001",
	DELEGIENT_APP_RUN_ID: "apprun-installed",
});

describe("applyDevInstance", () => {
	it("gives each linked worktree its own data, run file, profile", () => {
		const a: NodeJS.ProcessEnv = {};
		const b: NodeJS.ProcessEnv = {};
		const first = applyDevInstance(a, home, checkout("one", true));
		applyDevInstance(b, home, checkout("two", true));
		for (const key of ["DELEGIENT_DATA_DIR", "DELEGIENT_RUN_FILE", "DELEGIENT_DEV_ELECTRON_DIR"]) {
			expect(a[key]).toContain(path.join(home, ".delegient", "dev", "run-one-"));
			expect(b[key]).not.toBe(a[key]);
		}
		expect(first?.checkoutRoot).toBe(path.join(root, "one"));
	});

	it("ignores what a Delegient terminal inherits from the installed app", () => {
		const env: NodeJS.ProcessEnv = installed();
		applyDevInstance(env, home, checkout("copy", true));
		expect(env.DELEGIENT_DATA_DIR).toContain("run-copy-");
		expect(env.DELEGIENT_RUN_FILE).toContain("run-copy-");
		expect(env.DELEGIENT_PORT).toBeUndefined();
		expect(env.DELEGIENT_APP_RUN_ID).toBeUndefined();
	});

	it("ignores another dev copy's state inherited through its terminal", () => {
		const other: NodeJS.ProcessEnv = {};
		applyDevInstance(other, home, checkout("one", true));
		const env: NodeJS.ProcessEnv = { ...other, DELEGIENT_PORT: "3501", DELEGIENT_SHELL_TERMINAL: "1" };
		applyDevInstance(env, home, checkout("two", true));
		expect(env.DELEGIENT_DATA_DIR).toContain("run-two-");
		expect(env.DELEGIENT_DEV_ELECTRON_DIR).toContain("run-two-");
		expect(env.DELEGIENT_PORT).toBeUndefined();
	});

	it("keeps a folder passed on purpose, and still picks the copy's own port", () => {
		for (const dataDir of [path.join(root, "lab"), path.join(home, ".delegient", "dev", "onboarding", "data")]) {
			const env: NodeJS.ProcessEnv = { DELEGIENT_DATA_DIR: dataDir, DELEGIENT_PORT: "4100" };
			const instance = applyDevInstance(env, home, checkout(`copy-${path.basename(path.dirname(dataDir))}`, true));
			expect(env.DELEGIENT_DATA_DIR).toBe(dataDir);
			expect(env.DELEGIENT_PORT).toBe("4100");
			expect(instance?.preferredPort).toBeNull();
		}
	});

	it("opens the real data only when asked, still with its own run file", () => {
		const env: NodeJS.ProcessEnv = { ...installed(), DELEGIENT_DEV_REAL_DATA: "1" };
		applyDevInstance(env, home, checkout("copy", true));
		expect(env.DELEGIENT_DATA_DIR).toBe(installed().DELEGIENT_DATA_DIR);
		expect(env.DELEGIENT_RUN_FILE).toContain("run-copy-");
		expect(env.DELEGIENT_PORT).toBeUndefined();
	});

	it("leaves the main checkout on today's defaults, minus the installed app's values", () => {
		const env: NodeJS.ProcessEnv = installed();
		const instance = applyDevInstance(env, home, checkout("main", false));
		expect(instance?.preferredPort).toBe(3002);
		expect(env.DELEGIENT_DATA_DIR).toBeUndefined();
		expect(env.DELEGIENT_RUN_FILE).toBeUndefined();
		expect(env.DELEGIENT_PORT).toBeUndefined();
		expect(env.DELEGIENT_DEV_ELECTRON_DIR).toBeUndefined();
	});

	it("does nothing outside a git checkout", () => {
		const env: NodeJS.ProcessEnv = {};
		expect(applyDevInstance(env, home, path.join(root, "nowhere"))).toBeNull();
		expect(env).toEqual({});
	});
});

describe("claimDevPort", () => {
	const instanceFor = (name: string) => applyDevInstance({}, home, checkout(name, true))!;

	it("is stable for one copy and never shared by two", async () => {
		const one = instanceFor("one");
		const two = instanceFor("two");
		const free = async () => true;
		const [a, b] = await Promise.all([claimDevPort(one, free), claimDevPort(two, free)]);
		expect(a).not.toBe(b);
		expect(await claimDevPort(one, free)).toBe(a);
	});

	it("moves on when another process holds its port, unless that is its own daemon", async () => {
		const one = instanceFor("one");
		const first = await claimDevPort(one, async () => true);
		const next = await claimDevPort(one, async (port) => port !== first);
		expect(next).not.toBe(first);
		writeFileSync(one.runFile, JSON.stringify({ pid: process.pid, port: next }));
		expect(await claimDevPort(one, async () => false)).toBe(next);
	});

	it("frees the port of a copy that no longer exists", async () => {
		const gone = instanceFor("gone");
		const port = await claimDevPort(gone, async () => true);
		rmSync(gone.checkoutRoot, { recursive: true, force: true });
		const other = instanceFor("other");
		const only = async (candidate: number) => candidate === port;
		expect(await claimDevPort(other, only)).toBe(port);
	});

	it("keeps the main checkout on 3002 unless somebody else is there", async () => {
		const main = applyDevInstance({}, home, checkout("main", false))!;
		expect(await claimDevPort(main, async () => true)).toBe(3002);
		expect(await claimDevPort(main, async (port) => port !== 3002)).not.toBe(3002);
	});

	it("sees a real listener as busy", async () => {
		const one = instanceFor("one");
		const first = await claimDevPort(one);
		const server = net.createServer();
		await new Promise<void>((resolve) => server.listen(first, "127.0.0.1", resolve));
		try {
			expect(await claimDevPort(one)).not.toBe(first);
		} finally {
			server.close();
		}
	});

	// Only the connection finds this one: a bind on 127.0.0.1 succeeds beside it,
	// as it does beside a server on every interface on macOS.
	it("sees a listener that a loopback bind would miss", async () => {
		const one = instanceFor("one");
		const first = await claimDevPort(one);
		const server = net.createServer();
		await new Promise<void>((resolve) => server.listen(first, "::1", resolve));
		try {
			expect(await claimDevPort(one)).not.toBe(first);
		} finally {
			server.close();
		}
	});

	it("never gives a stale port to two launches in separate processes", async () => {
		// The module as the processes run it, in the same relative layout.
		for (const [source, target] of [
			["dev-instance.ts", "frontend/src/main/dev-instance.js"],
			["../../../packages/shared/telemetry/ao-error.ts", "packages/shared/telemetry/ao-error.js"],
		]) {
			const out = path.join(root, "build", target);
			mkdirSync(path.dirname(out), { recursive: true });
			const options = { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022, esModuleInterop: true };
			writeFileSync(out, ts.transpileModule(readFileSync(path.join(__dirname, source), "utf8"), { compilerOptions: options }).outputText);
		}
		const portsDir = path.join(root, "ports");
		mkdirSync(portsDir);
		writeFileSync(path.join(portsDir, "3500"), path.join(root, "deleted-checkout"));
		// Every launch starts at once and dawdles between reading a stale claim
		// and removing it, which is where two of them would take the same port.
		const script = `
			const fs = require("node:fs");
			const pause = (ms) => Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, ms);
			const remove = fs.rmSync;
			fs.rmSync = (...args) => { pause(100); remove(...args); };
			const { claimDevPort } = require(${JSON.stringify(path.join(root, "build", "frontend/src/main/dev-instance.js"))});
			const instance = JSON.parse(process.argv[1]);
			const slowly = () => new Promise((resolve) => setTimeout(() => resolve(true), 20));
			pause(Math.max(0, Number(process.argv[2]) - Date.now()));
			claimDevPort(instance, slowly).then((port) => process.stdout.write(String(port)));
		`;
		const startAt = String(Date.now() + 1_000);
		const launches = Array.from({ length: 8 }, (_, index) => {
			const checkoutRoot = path.join(root, `racer-${index}`);
			mkdirSync(checkoutRoot);
			const instance = { checkoutRoot, stateDir: checkoutRoot, runFile: path.join(checkoutRoot, "running.json"), portsDir, preferredPort: null };
			return promisify(execFile)(process.execPath, ["-e", script, JSON.stringify(instance), startAt]);
		});
		const ports = (await Promise.all(launches)).map(({ stdout }) => Number(stdout));
		expect(new Set(ports).size).toBe(8);
		expect(ports).toContain(3500);
	}, 30_000);

	it("fails when no port is free", async () => {
		await expect(claimDevPort(instanceFor("one"), async () => false)).rejects.toThrow(/free port/);
	});
});
