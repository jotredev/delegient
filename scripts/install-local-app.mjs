// Builds the desktop app from this checkout and installs it into /Applications.
//
// Usage: npm run app
//
// macOS only. The build has no Apple certificate, so the app is sealed with an
// ad-hoc signature after packaging: Electron's own ad-hoc signature breaks once
// the packager rewrites Info.plist. DELEGIENT_APP_DEST overrides the install path.
//
// An open Delegient is asked to restart the way an update does, which leaves
// agents running. Their processes (chat hosts, delegient-mcp, the ACP runtime)
// stay alive across the replacement, so only the app and its daemon are waited for.
import { spawn, spawnSync } from "node:child_process";
import { randomUUID } from "node:crypto";
import {
	closeSync,
	constants,
	existsSync,
	mkdirSync,
	openSync,
	readFileSync,
	readSync,
	realpathSync,
	renameSync,
	rmSync,
	statSync,
} from "node:fs";
import { homedir, tmpdir } from "node:os";
import { basename, dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const scriptPath = fileURLToPath(import.meta.url);
const repoRoot = fileURLToPath(new URL("..", import.meta.url));
const installRoots = [".", "frontend", "packages/product-ui"];

// Shared with frontend/src/main/local-update-restart.ts.
export const RESTART_FLAG = "--delegient-update-restart=";
export const RESTART_FILE = "local-update-restart.json";

export const TIMEOUTS = {
	// The app ignores a request older than requestTtl, so it can never quit after
	// this script has stopped waiting for its answer.
	requestTtl: 15_000,
	answer: 20_000,
	quit: 120_000,
	daemonExit: 60_000,
	ready: 180_000,
	appStart: 30_000,
};

// npm writes node_modules/.package-lock.json on every install. A lockfile newer
// than that marker (or a missing marker) means the dependencies are stale.
export function needsInstall(packageDir) {
	const lock = join(packageDir, "package-lock.json");
	const marker = join(packageDir, "node_modules", ".package-lock.json");
	if (!existsSync(lock)) return false;
	if (!existsSync(marker)) return true;
	return statSync(lock).mtimeMs > statSync(marker).mtimeMs;
}

export const appExecutable = (bundle) => join(bundle, "Contents", "MacOS", "delegient");

export function packagedAppPath(frontendDir, arch) {
	return join(frontendDir, "out", `Delegient-darwin-${arch}`, "Delegient.app");
}

// The app, its helpers and its daemon running from the installed bundle, out of
// `ps -axo pid=,uid=,command=`. Agent processes started from it are left out.
export function appProcesses(bundlePath, psOutput) {
	const contents = `${bundlePath}/Contents/`;
	const daemon = `${contents}Resources/daemon/delegient`;
	const found = { app: [], helpers: [], daemon: [] };
	for (const line of psOutput.split("\n")) {
		const match = line.match(/^\s*(\d+)\s+(\d+)\s+(.*?)\s*$/);
		if (!match) continue;
		const [, pid, uid, command] = match;
		const entry = { pid: Number(pid), uid: Number(uid) };
		if (command.startsWith(`${contents}MacOS/`)) {
			// The request itself is a short-lived second instance, not the app.
			if (!command.includes(RESTART_FLAG)) found.app.push(entry);
		} else if (command.startsWith(`${contents}Frameworks/`)) {
			found.helpers.push(entry);
		} else if (["daemon", "serve", "start"].some((verb) => `${command} `.startsWith(`${daemon} ${verb} `))) {
			found.daemon.push(entry);
		}
	}
	return found;
}

const count = (found) => found.app.length + found.helpers.length + found.daemon.length;

// The app is opened with what a Finder launch would give it, not with the
// calling terminal's environment: inside a Delegient session that environment
// belongs to one agent.
export function launchEnvironment(env) {
	const names = ["HOME", "USER", "LOGNAME", "SHELL", "TMPDIR", "LANG", "SSH_AUTH_SOCK"];
	if (!env.DELEGIENT_SESSION_ID) names.push("DELEGIENT_DATA_DIR", "DELEGIENT_RUN_FILE", "DELEGIENT_PORT");
	const clean = { PATH: "/usr/bin:/bin:/usr/sbin:/sbin" };
	for (const name of names) if (env[name]) clean[name] = env[name];
	return clean;
}

export function systemIo(env = process.env) {
	const childEnv = launchEnvironment(env);
	// The app's state directory comes from what it is opened with: a run file the
	// calling session inherited is not where the app answers.
	const runFile = childEnv.DELEGIENT_RUN_FILE || join(childEnv.HOME || homedir(), ".delegient", "running.json");
	return {
		uid: process.getuid?.(),
		stateDir: dirname(runFile),
		ps() {
			const result = spawnSync("ps", ["-axwwo", "pid=,uid=,command="], { encoding: "utf8", maxBuffer: 64 << 20 });
			// An unreadable process list must never look like a closed app.
			if (result.status !== 0 || !result.stdout) throw new Error("Could not list running processes.");
			return result.stdout;
		},
		// A second instance hands its arguments to the open app and exits. Only a
		// process of the same user on this machine can reach that socket.
		request(bundle, argument) {
			const child = spawn(appExecutable(bundle), [argument], {
				env: childEnv,
				stdio: "ignore",
				detached: true,
			});
			child.on("error", (error) => console.error(error.message));
			child.unref();
		},
		open(bundle) {
			const result = spawnSync("/usr/bin/open", ["-n", bundle], { env: childEnv, stdio: "inherit" });
			if (result.status !== 0) throw new Error(`Could not open ${bundle}.`);
		},
		// running.json names a daemon that is alive.
		daemonReady(daemonPids) {
			try {
				return daemonPids.includes(JSON.parse(readFileSync(runFile, "utf8")).pid);
			} catch {
				return false;
			}
		},
		now: () => Date.now(),
		sleep: (ms) => new Promise((resolve) => setTimeout(resolve, ms)),
		log: (message) => console.log(message),
		fs: { rename: renameSync, remove: (path) => rmSync(path, { recursive: true, force: true }) },
	};
}

async function waitFor(io, timeout, check) {
	const deadline = io.now() + timeout;
	for (;;) {
		const result = check();
		if (result) return result;
		if (io.now() >= deadline) return undefined;
		await io.sleep(250);
	}
}

function readAnswer(io, id) {
	try {
		const answer = JSON.parse(readFileSync(join(io.stateDir, RESTART_FILE), "utf8"));
		return answer.id === id ? answer.status : undefined;
	} catch {
		return undefined;
	}
}

function assertOwnApp(io, found) {
	if (found.app.some((entry) => entry.uid !== io.uid)) {
		throw new Error("Delegient is open under another user. Only that user can restart it.");
	}
	if (found.app.length === 0 && count(found) > 0) {
		throw new Error(
			"Delegient's daemon or helpers are still running without the app. Stop them and run npm run app again.",
		);
	}
}

// The open app answers in its own state directory. Its daemon's running.json
// there is what shows that it is the one this script reads.
export function assertReadableState(io, found) {
	if (found.app.length > 0 && !io.daemonReady(found.daemon.map((entry) => entry.pid))) {
		throw new Error(
			`The open Delegient has no running daemon in ${io.stateDir}. Quit it and run npm run app again.`,
		);
	}
}

// A leftover backup comes from a run that could not put things back, so it may
// be the last version that works, of this destination or another in the folder.
export function assertNoLeftover(dest) {
	const previous = previousPath(dest);
	if (existsSync(previous)) {
		throw new Error(
			`A previous version is still at ${previous}. Move it away or back to its place and run npm run app again.`,
		);
	}
}

// Asks the open app to quit for an update and waits for it and its daemon to
// end. Throws, with the app still usable, when that does not happen.
export async function quitForUpdate(bundle, io) {
	const id = randomUUID();
	io.fs.remove(join(io.stateDir, RESTART_FILE));
	io.request(bundle, `${RESTART_FLAG}${id}:${io.now() + TIMEOUTS.requestTtl}`);
	if (!(await waitFor(io, TIMEOUTS.answer, () => readAnswer(io, id)))) {
		throw new Error(
			"The installed Delegient did not understand the restart request. Quit it and run npm run app again.",
		);
	}

	io.log("Waiting for Delegient to quit. If it shows a dialog about an unsent draft, answer it.");
	const running = () => appProcesses(bundle, io.ps());
	let cancelled = false;
	try {
		let deadline = io.now() + TIMEOUTS.quit;
		await waitFor(io, Number.POSITIVE_INFINITY, () => {
			const status = readAnswer(io, id);
			// Only a decision about an unsent draft may take as long as it takes:
			// the app can still quit then, and only this script reopens it.
			if (status === "asking") deadline = io.now() + TIMEOUTS.quit;
			// The app removes an answer it could not overwrite with "cancelled".
			cancelled = status === "cancelled" || !existsSync(join(io.stateDir, RESTART_FILE));
			return cancelled || running().app.length === 0 || io.now() >= deadline;
		});
		if (!cancelled && running().app.length > 0) {
			throw new Error("Delegient accepted the restart but did not quit.");
		}
		// The app writes this as it quits. Without it the app closed some other
		// way, or a cancelled quit could not be written down: change nothing.
		if (!cancelled && readAnswer(io, id) !== "quitting") {
			throw new Error("Delegient closed without confirming that it quit for the update.");
		}
		if (!cancelled && !(await waitFor(io, TIMEOUTS.daemonExit, () => count(running()) === 0))) {
			throw new Error("Delegient quit but its daemon or helpers are still running.");
		}
	} catch (error) {
		io.open(bundle);
		throw new Error(`${error.message} Reopened the installed version.`);
	}
	if (cancelled) throw new Error("The restart was cancelled in Delegient.");
}

// Whether the freshly opened app is up with its daemon: "ready", "gone" when
// the app never started or exited, or "stuck" when it runs without a daemon.
async function startState(bundle, io) {
	const startedBy = io.now() + TIMEOUTS.appStart;
	let seen = false;
	const state = await waitFor(io, TIMEOUTS.ready, () => {
		const found = appProcesses(bundle, io.ps());
		if (found.app.length === 0) return seen || io.now() >= startedBy ? "gone" : undefined;
		seen = true;
		return io.daemonReady(found.daemon.map((entry) => entry.pid)) ? "ready" : undefined;
	});
	return state ?? "stuck";
}

// Replaces dest with the verified copy in staging. An open app is restarted
// around the swap; any failure leaves the previous version installed and, when
// it was open, open again.
export async function swapApp({ dest, staging }, io) {
	const previous = previousPath(dest);
	assertNoLeftover(dest);
	const found = appProcesses(dest, io.ps());
	assertOwnApp(io, found);
	assertReadableState(io, found);
	const wasOpen = found.app.length > 0;
	if (wasOpen) {
		io.log("Asking Delegient to restart for the update; agents keep running");
		await quitForUpdate(dest, io);
	}

	const hadPrevious = existsSync(dest);
	let movedAside = false;
	let installed = false;
	const restore = () => {
		try {
			if (installed) io.fs.rename(dest, staging);
			if (movedAside) io.fs.rename(previous, dest);
		} finally {
			// Whatever is installed now gets opened, even if moving it back failed.
			if (wasOpen) io.open(dest);
		}
	};
	try {
		if (hadPrevious) {
			io.fs.rename(dest, previous);
			movedAside = true;
		}
		io.fs.rename(staging, dest);
		installed = true;
		if (wasOpen) io.open(dest);
	} catch (error) {
		restore();
		throw error;
	}

	// Only ever the copy this run moved aside.
	const discardPrevious = () => {
		if (movedAside) io.fs.remove(previous);
	};

	if (!wasOpen) {
		discardPrevious();
		io.log(`Installed ${dest}. Open Delegient from Applications.`);
		return;
	}

	let state;
	try {
		state = await startState(dest, io);
	} catch (error) {
		// Whether it started is unknown: make sure something is open.
		io.open(dest);
		throw new Error(`${error.message} The previous version is at ${previous}.`);
	}
	if (state === "stuck") {
		// Still running: it has to agree to quit before the old version returns.
		try {
			await quitForUpdate(dest, io);
		} catch (error) {
			// If it is gone by now, nothing holds the old version back.
			if (appProcesses(dest, io.ps()).app.length > 0) {
				throw new Error(
					`The new version opened but its daemon did not start. ${error.message} The previous version is at ${previous}.`,
				);
			}
		}
	}
	if (state !== "ready") {
		// Its daemon may outlive it, still holding the data the old one would open.
		try {
			const gone = () => count(appProcesses(dest, io.ps())) === 0;
			if (!(await waitFor(io, TIMEOUTS.daemonExit, gone))) {
				throw new Error("The new version did not start and its daemon or helpers are still running.");
			}
		} catch (error) {
			io.open(dest);
			throw new Error(`${error.message} The previous version is at ${previous}.`);
		}
		restore();
		throw new Error("The new version did not start. Restored and reopened the previous version.");
	}
	discardPrevious();
	io.log(`Installed ${dest} and reopened Delegient.`);
}

export const stagingPath = (dest) => join(dirname(dest), ".Delegient.app.installing");
const previousPath = (dest) => join(dirname(dest), ".Delegient.app.previous");

// The installed bundle this run replaces. Everything it moves or deletes is
// this path or a fixed name beside it.
export function destination(env) {
	const requested = resolve(env.DELEGIENT_APP_DEST || "/Applications/Delegient.app");
	if (!requested.endsWith(".app")) {
		throw new Error(`DELEGIENT_APP_DEST must name an app bundle ending in .app, not ${requested}.`);
	}
	// The process list shows real paths, so a destination behind a link has to match.
	return join(realpathSync(dirname(requested)), basename(requested));
}

// macOS open(2) flag: lock the file in the same step that opens it.
const O_EXLOCK = 0x20;

// One install at a time, so no run touches the copies another one made. The
// system holds the lock while any process has this descriptor open, so it
// passes to the detached swap with it and is never left behind.
export function claimInstall(dest) {
	const lock = join(dirname(dest), ".Delegient.app.installer.lock");
	try {
		return openSync(lock, constants.O_RDONLY | constants.O_CREAT | O_EXLOCK | constants.O_NONBLOCK, 0o644);
	} catch (error) {
		if (error.code !== "EAGAIN") throw error;
		throw new Error(`Another npm run app is installing to ${dest}.`);
	}
}

function run(command, args, cwd) {
	const result = spawnSync(command, args, { cwd, stdio: "inherit" });
	if (result.status !== 0) {
		throw new Error(`${command} ${args.join(" ")} failed in ${cwd}`);
	}
}

// Builds, signs and copies the new version next to the destination while the
// app stays open. Returns the verified copy; the destination is not touched.
export function prepareApp({ root, dest, arch, exec }) {
	for (const dir of installRoots) {
		const packageDir = join(root, dir);
		if (needsInstall(packageDir)) {
			console.log(`Installing dependencies in ${dir}`);
			exec("npm", ["ci", "--no-audit", "--no-fund"], packageDir);
		}
	}

	const frontendDir = join(root, "frontend");
	console.log("Building the app");
	exec("npm", ["run", "package"], frontendDir);

	const built = packagedAppPath(frontendDir, arch);
	if (!existsSync(built)) {
		throw new Error(`The build finished but ${built} is missing.`);
	}
	exec("codesign", ["--force", "--deep", "--sign", "-", built], root);
	exec("codesign", ["--verify", "--deep", "--strict", built], root);

	// Copy next to the destination first so a failed copy never leaves it half-written.
	const staging = stagingPath(dest);
	rmSync(staging, { recursive: true, force: true });
	try {
		exec("ditto", [built, staging], root);
		exec("codesign", ["--verify", "--deep", "--strict", staging], root);
	} catch (error) {
		rmSync(staging, { recursive: true, force: true });
		throw error;
	}
	return staging;
}

// The app skips moving an older install's ~/.ao once its state directory exists,
// so the log never creates it. The build's caches still do.
export const logDirectory = (stateDir) => (existsSync(stateDir) ? join(stateDir, "logs") : tmpdir());

// Restarting the app can close the terminal this runs in, so the swap continues
// in its own session and this process only relays its output.
export async function swapDetached(stateDir, lock, env = process.env) {
	const logDir = logDirectory(stateDir);
	mkdirSync(logDir, { recursive: true });
	const logPath = join(logDir, "local-install.log");
	const log = openSync(logPath, "w");
	let child;
	try {
		child = spawn(process.execPath, [scriptPath, "--swap"], {
			detached: true,
			env,
			// The fourth descriptor keeps the install locked while the swap runs.
			stdio: ["ignore", log, log, lock],
		});
	} finally {
		closeSync(log);
	}
	const reader = openSync(logPath, "r");
	const buffer = Buffer.alloc(64 * 1024);
	const relay = () => {
		for (let read = readSync(reader, buffer); read > 0; read = readSync(reader, buffer)) {
			process.stdout.write(buffer.subarray(0, read));
		}
	};
	const timer = setInterval(relay, 200);
	try {
		const code = await new Promise((resolve, reject) => {
			child.on("error", reject);
			child.on("exit", resolve);
		});
		process.exitCode = code ?? 1;
	} finally {
		clearInterval(timer);
		relay();
		closeSync(reader);
	}
}

async function swapAndClean(dest, io) {
	const staging = stagingPath(dest);
	try {
		await swapApp({ dest, staging }, io);
	} finally {
		io.fs.remove(staging);
	}
}

async function main(argv) {
	// Checked before anything runs: the swap takes no paths, so it can only ever
	// clean up the copy made beside the destination.
	if (argv.length > 0 && !(argv.length === 1 && argv[0] === "--swap")) {
		throw new Error(`Unexpected arguments: ${argv.join(" ")}`);
	}
	if (process.platform !== "darwin") {
		throw new Error("npm run app installs the macOS app and only runs on macOS.");
	}
	const io = systemIo();
	const dest = destination(process.env);
	// The detached swap inherits the lock of the run that started it.
	if (argv[0] === "--swap") {
		await swapAndClean(dest, io);
		return;
	}
	const lock = claimInstall(dest);
	try {
		// Fail before a long build when the swap could not happen anyway.
		assertNoLeftover(dest);
		const found = appProcesses(dest, io.ps());
		assertOwnApp(io, found);
		assertReadableState(io, found);
		prepareApp({ root: repoRoot, dest, arch: process.arch, exec: run });
		// Always detached: the app may be opened at any moment, and restarting it
		// must not depend on this terminal.
		await swapDetached(io.stateDir, lock);
	} finally {
		closeSync(lock);
	}
}

if (process.argv[1] && realpathSync(process.argv[1]) === scriptPath) {
	try {
		await main(process.argv.slice(2));
	} catch (error) {
		console.error(error.message);
		process.exitCode = 1;
	}
}
