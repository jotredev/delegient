// @vitest-environment node
import { mkdirSync, mkdtempSync, realpathSync, rmSync, writeFileSync } from "node:fs";
import net from "node:net";
import os from "node:os";
import path from "node:path";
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

	it("ignores another copy's dev state", () => {
		const other: NodeJS.ProcessEnv = {};
		applyDevInstance(other, home, checkout("one", true));
		const env: NodeJS.ProcessEnv = { ...other, DELEGIENT_PORT: "3501" };
		applyDevInstance(env, home, checkout("two", true));
		expect(env.DELEGIENT_DATA_DIR).toContain("run-two-");
		expect(env.DELEGIENT_DEV_ELECTRON_DIR).toContain("run-two-");
		expect(env.DELEGIENT_PORT).toBeUndefined();
	});

	it("keeps explicit paths outside Delegient's home", () => {
		const env: NodeJS.ProcessEnv = { DELEGIENT_DATA_DIR: path.join(root, "lab"), DELEGIENT_PORT: "4100" };
		const instance = applyDevInstance(env, home, checkout("copy", true));
		expect(env.DELEGIENT_DATA_DIR).toBe(path.join(root, "lab"));
		expect(env.DELEGIENT_PORT).toBe("4100");
		expect(instance).toBeNull();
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
		expect(applyDevInstance(env, home, checkout("main", false))).toBeNull();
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

	it("fails when no port is free", async () => {
		await expect(claimDevPort(instanceFor("one"), async () => false)).rejects.toThrow(/free port/);
	});
});
