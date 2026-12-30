import assert from "node:assert/strict";
import { spawn, spawnSync } from "node:child_process";
import { closeSync, existsSync, mkdirSync, mkdtempSync, readFileSync, renameSync, rmSync, utimesSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { test } from "node:test";

import {
	appExecutable,
	appProcesses,
	claimInstall,
	destination,
	launchEnvironment,
	logDirectory,
	needsInstall,
	packagedAppPath,
	prepareApp,
	RESTART_FILE,
	RESTART_FLAG,
	swapApp,
	stagingPath,
	swapDetached,
	systemIo,
} from "./install-local-app.mjs";

function packageDir(t) {
	const dir = mkdtempSync(join(tmpdir(), "delegient-app-install-"));
	t.after(() => rmSync(dir, { recursive: true, force: true }));
	return dir;
}

test("installs when node_modules was never installed", (t) => {
	const dir = packageDir(t);
	writeFileSync(join(dir, "package-lock.json"), "{}");
	assert.equal(needsInstall(dir), true);
});

test("installs only when the lockfile is newer than the last install", (t) => {
	const dir = packageDir(t);
	const lock = join(dir, "package-lock.json");
	const marker = join(dir, "node_modules", ".package-lock.json");
	writeFileSync(lock, "{}");
	mkdirSync(join(dir, "node_modules"));
	writeFileSync(marker, "{}");

	utimesSync(lock, 1000, 1000);
	utimesSync(marker, 2000, 2000);
	assert.equal(needsInstall(dir), false);

	utimesSync(lock, 3000, 3000);
	assert.equal(needsInstall(dir), true);
});

test("skips folders without a lockfile", (t) => {
	assert.equal(needsInstall(packageDir(t)), false);
});

test("points at the packaged app for the machine's architecture", () => {
	assert.equal(packagedAppPath("/repo/frontend", "arm64"), "/repo/frontend/out/Delegient-darwin-arm64/Delegient.app");
	assert.equal(packagedAppPath("/repo/frontend", "x64"), "/repo/frontend/out/Delegient-darwin-x64/Delegient.app");
});

test("finds the app, its helpers and its daemon but not the agents' processes", () => {
	const app = "/Applications/Delegient.app";
	const ps = [
		`  101 501 ${app}/Contents/MacOS/Delegient`,
		`  102 501 ${app}/Contents/Frameworks/Delegient Helper.app/Contents/MacOS/Delegient Helper --type=gpu`,
		`  103 501 ${app}/Contents/Resources/daemon/delegient daemon`,
		`  104 501 ${app}/Contents/Resources/daemon/delegient-chat-host s1 /data /work`,
		`  105 501 ${app}/Contents/Resources/daemon/delegient-mcp`,
		`  106 501 ${app}/Contents/Resources/acp-runtime/node/bin/node ${app}/Contents/Resources/acp-runtime/index.js`,
		`  107 501 ${app}/Contents/Resources/daemon/delegient agent-process supervise`,
		`  108 501 ${app}/Contents/Resources/daemon/delegient hooks claude`,
		`  109 501 ${app}.old/Contents/MacOS/Delegient`,
		`  112     1 ${app}/Contents/Resources/agent-browser/agent-browser`,
		`  110 501 grep ${app}/Contents/MacOS/`,
		`  111 501 ${app}/Contents/MacOS/Delegient ${RESTART_FLAG}x`,
	].join("\n");
	const found = appProcesses(app, ps);
	assert.deepEqual(found.app, [{ pid: 101, uid: 501 }]);
	assert.deepEqual(found.helpers, [{ pid: 102, uid: 501 }]);
	assert.deepEqual(found.daemon, [{ pid: 103, uid: 501 }]);
});

test("does not open the app with a session's environment", () => {
	const env = { HOME: "/h", PATH: "/agent/bin", DELEGIENT_DATA_DIR: "/d", ELECTRON_RUN_AS_NODE: "1" };
	assert.deepEqual(launchEnvironment({ ...env, DELEGIENT_SESSION_ID: "s" }), {
		HOME: "/h",
		PATH: "/usr/bin:/bin:/usr/sbin:/sbin",
	});
	assert.equal(launchEnvironment(env).DELEGIENT_DATA_DIR, "/d");
});

// An installed "Old" app, a staged "New" one and a fake machine around them.
function machine(t, { open = true, answer = "accepted", starts = "ready", agents = true } = {}) {
	const root = packageDir(t);
	const dest = join(root, "Delegient.app");
	const staging = join(root, ".Delegient.app.installing");
	for (const [bundle, version] of [
		[dest, "old"],
		[staging, "new"],
	]) {
		mkdirSync(bundle, { recursive: true });
		writeFileSync(join(bundle, "version"), version);
	}

	const version = () => readFileSync(join(dest, "version"), "utf8");
	const state = { app: open, daemon: open, version: open ? "old" : undefined, time: 0 };
	const events = [];
	const logs = [];
	const io = {
		uid: 501,
		stateDir: root,
		ps() {
			const lines = [];
			if (state.app) lines.push(`1 501 ${dest}/Contents/MacOS/Delegient`);
			if (state.daemon) lines.push(`2 501 ${dest}/Contents/Resources/daemon/delegient daemon`);
			if (agents) lines.push(`3 501 ${dest}/Contents/Resources/daemon/delegient-chat-host s1`);
			return lines.join("\n");
		},
		request(bundle, argument) {
			events.push(`request ${version()}`);
			assert.ok(argument.startsWith(RESTART_FLAG));
			const [id] = argument.slice(RESTART_FLAG.length).split(":");
			if (answer === "none") return;
			const write = (status) => writeFileSync(join(root, RESTART_FILE), JSON.stringify({ id, status }));
			write(answer);
			if (answer === "accepted") {
				write("quitting");
				state.app = state.daemon = false;
			}
		},
		open() {
			events.push(`open ${version()}`);
			state.version = version();
			const outcome = state.version === "new" ? starts : "ready";
			state.app = outcome === "ready" || outcome === "stuck";
			// "orphan": the app exits while its daemon is still starting.
			state.daemon = outcome === "ready" || outcome === "orphan";
		},
		daemonReady: (pids) => pids.length > 0,
		now: () => state.time,
		sleep: async (ms) => {
			state.time += ms;
		},
		log: (message) => logs.push(message),
		fs: { rename: renameSync, remove: (path) => rmSync(path, { recursive: true, force: true }) },
	};
	return { root, dest, staging, io, events, logs, version, state };
}

test("restarts an open app around the swap, with agents still running", async (t) => {
	const m = machine(t);
	await swapApp(m, m.io);
	assert.equal(m.version(), "new");
	assert.deepEqual(m.events, ["request old", "open new"]);
	assert.equal(existsSync(join(m.root, ".Delegient.app.previous")), false);
});

test("installs a closed app without asking or opening anything", async (t) => {
	const m = machine(t, { open: false });
	await swapApp(m, m.io);
	assert.equal(m.version(), "new");
	assert.deepEqual(m.events, []);
	assert.match(m.logs.at(-1), /Open Delegient from Applications/);
});

// A quit can leave agent-browser's own daemon behind, reparented to launchd.
test("installs a closed app when only a loose agent-browser is left from it", async (t) => {
	const m = machine(t, { open: false, agents: false });
	const loose = `91 501 ${m.dest}/Contents/Resources/agent-browser/agent-browser`;
	m.io.ps = () => loose;
	await swapApp(m, m.io);
	assert.equal(m.version(), "new");
	assert.deepEqual(m.events, []);
});

for (const [name, path] of [
	["daemon", "Resources/daemon/delegient daemon"],
	["Electron helper", "Frameworks/Delegient Helper.app/Contents/MacOS/Delegient Helper --type=gpu"],
]) {
	test(`refuses to replace a closed app whose ${name} is still running`, async (t) => {
		const m = machine(t, { open: false });
		m.io.ps = () => `7 501 ${m.dest}/Contents/${path}`;
		await assert.rejects(swapApp(m, m.io), /still running without the app/);
		assert.equal(m.version(), "old");
	});
}

test("asks to close a version that does not understand the request", async (t) => {
	const m = machine(t, { answer: "none" });
	await assert.rejects(swapApp(m, m.io), /did not understand.*Quit it/);
	assert.equal(m.version(), "old");
	assert.deepEqual(m.events, ["request old"]);
	assert.equal(m.state.app, true);
});

test("keeps the old version when the restart is cancelled", async (t) => {
	const m = machine(t, { answer: "cancelled" });
	await assert.rejects(swapApp(m, m.io), /cancelled/);
	assert.equal(m.version(), "old");
	assert.equal(m.state.app, true);
});

test("restores and reopens the old version when moving the new one fails", async (t) => {
	const m = machine(t);
	m.io.fs.rename = (from, to) => {
		if (from === m.staging) throw new Error("disk full");
		renameSync(from, to);
	};
	await assert.rejects(swapApp(m, m.io), /disk full/);
	assert.equal(m.version(), "old");
	assert.deepEqual(m.events, ["request old", "open old"]);
});

test("restores the old version when the new one exits at start", async (t) => {
	const m = machine(t, { starts: "gone" });
	await assert.rejects(swapApp(m, m.io), /did not start/);
	assert.equal(m.version(), "old");
	assert.deepEqual(m.events, ["request old", "open new", "open old"]);
});

test("asks a new version without a daemon to quit before restoring", async (t) => {
	const m = machine(t, { starts: "stuck" });
	await assert.rejects(swapApp(m, m.io), /did not start/);
	assert.equal(m.version(), "old");
	assert.deepEqual(m.events, ["request old", "open new", "request new", "open old"]);
});

test("refuses an app opened by another user", async (t) => {
	const m = machine(t);
	m.io.uid = 502;
	await assert.rejects(swapApp(m, m.io), /another user/);
	assert.deepEqual(m.events, []);
	assert.equal(m.version(), "old");
});

for (const [name, fails] of [
	["build", (command, args) => command === "npm" && args.includes("package")],
	["signing", (command) => command === "codesign"],
	["copy", (command) => command === "ditto"],
]) {
	test(`leaves the installed app alone when the ${name} fails`, (t) => {
		const root = packageDir(t);
		const dest = join(root, "Delegient.app");
		mkdirSync(dest);
		writeFileSync(join(dest, "version"), "old");
		const exec = (command, args) => {
			if (command === "npm" && args.includes("package")) {
				mkdirSync(packagedAppPath(join(root, "frontend"), "arm64"), { recursive: true });
			}
			if (command === "ditto") mkdirSync(args[1]);
			if (fails(command, args)) throw new Error(`${name} failed`);
		};
		assert.throws(() => prepareApp({ root, dest, arch: "arm64", exec }), new RegExp(`${name} failed`));
		assert.equal(readFileSync(join(dest, "version"), "utf8"), "old");
		assert.equal(existsSync(join(root, ".Delegient.app.installing")), false);
	});
}

test("the swap takes no paths and removes nothing it was given", (t) => {
	const root = packageDir(t);
	const unrelated = join(root, "unrelated");
	mkdirSync(unrelated);
	const script = fileURLToPath(new URL("./install-local-app.mjs", import.meta.url));
	const result = spawnSync(process.execPath, [script, "--swap", unrelated], {
		env: { HOME: root, PATH: process.env.PATH, DELEGIENT_APP_DEST: join(root, "Delegient.app") },
		encoding: "utf8",
	});
	assert.equal(result.status, 1);
	assert.match(result.stderr, /Unexpected arguments/);
	assert.equal(existsSync(unrelated), true);
});

test("reads the app's state directory, not the one a session inherited", (t) => {
	const home = packageDir(t);
	mkdirSync(join(home, ".delegient"));
	writeFileSync(join(home, ".delegient", "running.json"), JSON.stringify({ pid: 42 }));
	const io = systemIo({ HOME: home, DELEGIENT_SESSION_ID: "s", DELEGIENT_RUN_FILE: "/dev-daemon/running.json" });
	assert.equal(io.stateDir, join(home, ".delegient"));
	assert.equal(io.daemonReady([42]), true);
});

test("refuses before asking when the open app uses another state directory", async (t) => {
	const m = machine(t);
	m.io.daemonReady = () => false;
	await assert.rejects(swapApp(m, m.io), /no running daemon in/);
	assert.deepEqual(m.events, []);
	assert.equal(m.version(), "old");
});

test("stays to reopen the app however long its draft dialog takes", async (t) => {
	const m = machine(t);
	const request = m.io.request;
	let answered;
	m.io.request = (bundle, argument) => {
		request(bundle, argument);
		answered = JSON.parse(readFileSync(join(m.root, RESTART_FILE), "utf8")).id;
		writeFileSync(join(m.root, RESTART_FILE), JSON.stringify({ id: answered, status: "asking" }));
		m.state.app = m.state.daemon = true;
	};
	m.io.sleep = async (ms) => {
		m.state.time += ms;
		if (m.version() === "old" && m.state.time > 30 * 60_000) {
			writeFileSync(join(m.root, RESTART_FILE), JSON.stringify({ id: answered, status: "quitting" }));
			m.state.app = m.state.daemon = false;
		}
	};
	await swapApp(m, m.io);
	assert.equal(m.version(), "new");
	assert.deepEqual(m.events, ["request old", "open new"]);
});

test("reopens the app when watching it quit fails", async (t) => {
	const m = machine(t);
	const ps = m.io.ps;
	m.io.ps = () => {
		if (m.events.length > 0) throw new Error("Could not list running processes.");
		return ps();
	};
	await assert.rejects(swapApp(m, m.io), /Could not list.*Reopened/);
	assert.deepEqual(m.events, ["request old", "open old"]);
});

test("reopens what is installed when moving the old version back fails", async (t) => {
	const m = machine(t, { starts: "gone" });
	m.io.fs.rename = (from, to) => {
		if (to === m.staging) throw new Error("busy");
		renameSync(from, to);
	};
	await assert.rejects(swapApp(m, m.io), /busy/);
	assert.deepEqual(m.events, ["request old", "open new", "open new"]);
});

test("keeps a previous version an earlier run left behind", async (t) => {
	const m = machine(t);
	const previous = join(m.root, ".Delegient.app.previous");
	mkdirSync(previous);
	await assert.rejects(swapApp(m, m.io), /previous version is still at/);
	assert.equal(existsSync(previous), true);
	assert.deepEqual(m.events, []);
});

test("only replaces an app bundle", (t) => {
	const root = packageDir(t);
	assert.throws(() => destination({ DELEGIENT_APP_DEST: root }), /ending in \.app/);
});

// The lock relies on macOS file locking, the only system the script installs on.
const macOnly = { skip: process.platform !== "darwin" };

test("lets one install run at a time", macOnly, (t) => {
	const dest = join(packageDir(t), "Delegient.app");
	const lock = claimInstall(dest);
	assert.throws(() => claimInstall(dest), /Another npm run app/);
	closeSync(lock);
	closeSync(claimInstall(dest));
});

test("keeps the lock while the detached swap holds it, and frees it after", macOnly, async (t) => {
	const dest = join(packageDir(t), "Delegient.app");
	const lock = claimInstall(dest);
	const swap = spawn(process.execPath, ["-e", "setInterval(() => {}, 1000)"], {
		stdio: ["ignore", "ignore", "ignore", lock],
	});
	closeSync(lock);
	assert.throws(() => claimInstall(dest), /Another npm run app/);
	swap.kill();
	await new Promise((resolve) => swap.on("exit", resolve));
	closeSync(claimInstall(dest));
});

test("does not create the state directory just to write its log", (t) => {
	const stateDir = join(packageDir(t), ".delegient");
	assert.equal(logDirectory(stateDir), tmpdir());
	assert.equal(existsSync(stateDir), false);
	mkdirSync(stateDir);
	assert.equal(logDirectory(stateDir), join(stateDir, "logs"));
});

// Puts the fake app in the state an answer leaves behind when it never quits.
function neverQuits(m, afterAnswer) {
	const request = m.io.request;
	m.io.request = (bundle, argument) => {
		request(bundle, argument);
		const file = join(m.root, RESTART_FILE);
		writeFileSync(file, JSON.stringify({ ...JSON.parse(readFileSync(file, "utf8")), status: "accepted" }));
		m.state.app = m.state.daemon = true;
		afterAnswer?.(file);
	};
	const sleep = m.io.sleep;
	m.io.sleep = async (ms) => {
		assert.ok(m.state.time < 60 * 60_000, "the installer is still waiting after an hour");
		await sleep(ms);
	};
}

test("stops waiting for an accepted restart that never quits", async (t) => {
	const m = machine(t);
	neverQuits(m);
	await assert.rejects(swapApp(m, m.io), /did not quit/);
	assert.equal(m.version(), "old");
	assert.equal(m.state.app, true);
});

test("takes a withdrawn answer as cancelled", async (t) => {
	const m = machine(t);
	neverQuits(m);
	// Removed after the script has read it, as a cancellation that could not be written.
	const sleep = m.io.sleep;
	m.io.sleep = async (ms) => {
		rmSync(join(m.root, RESTART_FILE), { force: true });
		await sleep(ms);
	};
	await assert.rejects(swapApp(m, m.io), /cancelled/);
	assert.deepEqual(m.events, ["request old"]);
	assert.ok(m.state.time < 1000);
});

test("waits for the new version's daemon before restoring the old one", async (t) => {
	const m = machine(t, { starts: "orphan" });
	const sleep = m.io.sleep;
	m.io.sleep = async (ms) => {
		await sleep(ms);
		if (m.state.time > 50_000 && m.state.version === "new") m.state.daemon = false;
	};
	let aliveAtRestore;
	m.io.fs.rename = (from, to) => {
		if (to === m.staging) aliveAtRestore = m.state.daemon;
		renameSync(from, to);
	};
	await assert.rejects(swapApp(m, m.io), /did not start. Restored/);
	assert.equal(aliveAtRestore, false);
	assert.equal(m.version(), "old");
});

test("keeps the previous version while the new one's daemon stays alive", async (t) => {
	const m = machine(t, { starts: "orphan" });
	await assert.rejects(swapApp(m, m.io), /still running. The previous version is at/);
	assert.equal(m.version(), "new");
	assert.equal(existsSync(join(m.root, ".Delegient.app.previous")), true);
	assert.deepEqual(m.events, ["request old", "open new", "open new"]);
});

test("installing before the first launch leaves an older install's state to migrate", macOnly, async (t) => {
	const home = packageDir(t);
	const dest = join(home, "Delegient.app");
	mkdirSync(join(home, ".ao"));
	mkdirSync(stagingPath(dest));
	const lock = claimInstall(dest);
	await swapDetached(systemIo({ HOME: home }).stateDir, lock, {
		HOME: home,
		PATH: process.env.PATH,
		DELEGIENT_APP_DEST: dest,
	});
	closeSync(lock);
	assert.equal(process.exitCode, 0);
	assert.equal(existsSync(dest), true);
	assert.equal(existsSync(join(home, ".ao")), true);
	assert.equal(existsSync(join(home, ".delegient")), false);
});

test("ends with a failure when the detached swap cannot start", (t) => {
	const root = packageDir(t);
	const script = new URL("./install-local-app.mjs", import.meta.url).href;
	const code = `
		import { openSync } from "node:fs";
		import { swapDetached } from ${JSON.stringify(script)};
		process.execPath = ${JSON.stringify(join(root, "no-node"))};
		await swapDetached(${JSON.stringify(root)}, openSync(${JSON.stringify(join(root, "lock"))}, "w"))
			.catch(() => (process.exitCode = 1));
	`;
	// A live relay timer would keep this process running until the timeout.
	const result = spawnSync(process.execPath, ["--input-type=module", "-e", code], { timeout: 10_000 });
	assert.equal(result.signal, null);
	assert.equal(result.status, 1);
});

test("runs the binary by its real name", () => {
	assert.equal(appExecutable("/a/Delegient.app"), "/a/Delegient.app/Contents/MacOS/delegient");
});

test("only reopens an app that closed without confirming it quit for the update", async (t) => {
	const m = machine(t);
	const request = m.io.request;
	m.io.request = (bundle, argument) => {
		request(bundle, argument);
		const file = join(m.root, RESTART_FILE);
		writeFileSync(file, JSON.stringify({ ...JSON.parse(readFileSync(file, "utf8")), status: "accepted" }));
	};
	await assert.rejects(swapApp(m, m.io), /without confirming.*Reopened/);
	assert.equal(m.version(), "old");
	assert.deepEqual(m.events, ["request old", "open old"]);
});

for (const name of ["daemon", "helper"]) {
	test(`reopens the untouched app when a ${name} outlives it`, async (t) => {
		const m = machine(t);
		const ps = m.io.ps;
		const lingering =
			name === "daemon"
				? "Resources/daemon/delegient daemon"
				: "Frameworks/Delegient Helper.app/Contents/MacOS/Delegient Helper";
		m.io.ps = () => (m.events.length ? `${ps()}\n9 501 ${m.dest}/Contents/${lingering}` : ps());
		await assert.rejects(swapApp(m, m.io), /still running.*Reopened/);
		assert.equal(m.version(), "old");
		assert.equal(existsSync(join(m.root, ".Delegient.app.previous")), false);
		assert.deepEqual(m.events, ["request old", "open old"]);
	});
}

test("opens the new version when it cannot tell whether it started", async (t) => {
	const m = machine(t);
	const ps = m.io.ps;
	m.io.ps = () => {
		if (m.events.includes("open new")) throw new Error("Could not list running processes.");
		return ps();
	};
	await assert.rejects(swapApp(m, m.io), /previous version is at/);
	assert.deepEqual(m.events, ["request old", "open new", "open new"]);
});

test("restores the old version when a stuck new one has already exited", async (t) => {
	const m = machine(t, { starts: "stuck" });
	const request = m.io.request;
	m.io.request = (bundle, argument) => {
		if (m.version() === "old") return request(bundle, argument);
		m.state.app = false;
	};
	await assert.rejects(swapApp(m, m.io), /did not start/);
	assert.equal(m.version(), "old");
	assert.deepEqual(m.events, ["request old", "open new", "open old"]);
});
