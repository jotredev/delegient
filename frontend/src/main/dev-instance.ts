// Gives `npm run dev` in each linked worktree its own data, run file, Electron
// profile and daemon port, all under ~/.delegient/dev, so copies of this
// repository run at once and none reaches the installed app's daemon.
import { createHash } from "node:crypto";
import { existsSync, mkdirSync, readdirSync, readFileSync, rmSync, statSync, writeFileSync } from "node:fs";
import net from "node:net";
import path from "node:path";
import { AoError } from "../../../packages/shared/telemetry/ao-error";

export type DevInstance = {
	checkoutRoot: string;
	stateDir: string;
	runFile: string;
	portsDir: string;
	// The main checkout's usual port; copies have none.
	preferredPort: number | null;
};

const MAIN_PORT = 3002;
const FIRST_PORT = 3500;
const PORT_COUNT = 500;
const LOCK_WAIT_MS = 10_000;
const PATH_KEYS = ["DELEGIENT_DATA_DIR", "DELEGIENT_RUN_FILE", "DELEGIENT_DEV_ELECTRON_DIR"] as const;

function isInside(parent: string, child: string): boolean {
	const relative = path.relative(parent, path.resolve(child));
	return relative === "" || (!relative.startsWith("..") && !path.isAbsolute(relative));
}

function findCheckout(from: string): { root: string; linked: boolean } | null {
	for (let dir = path.resolve(from); ; dir = path.dirname(dir)) {
		const git = path.join(dir, ".git");
		if (existsSync(git)) return { root: dir, linked: statSync(git).isFile() };
		if (path.dirname(dir) === dir) return null;
	}
}

// applyDevInstance rewrites env for a dev run started from appPath. A Delegient
// terminal hands down the data, run file, profile and port of the app it belongs
// to: the installed app's are dropped, and so are another dev copy's. Any other
// value was passed on purpose and is kept. Real data needs
// DELEGIENT_DEV_REAL_DATA=1, because it cannot be told apart from an inherited one.
export function applyDevInstance(env: NodeJS.ProcessEnv, home: string, appPath: string): DevInstance | null {
	const checkout = findCheckout(appPath);
	if (!checkout) return null;
	const delegientHome = path.join(home, ".delegient");
	const devDir = path.join(delegientHome, "dev");
	const slug = path.basename(checkout.root).replace(/[^a-zA-Z0-9-]/g, "-").slice(0, 24);
	const hash = createHash("sha256").update(checkout.root).digest("hex").slice(0, 6);
	const stateDir = checkout.linked ? path.join(devDir, `run-${slug}-${hash}`) : devDir;
	const own = {
		DELEGIENT_DATA_DIR: path.join(stateDir, "data"),
		DELEGIENT_RUN_FILE: path.join(stateDir, "running.json"),
		DELEGIENT_DEV_ELECTRON_DIR: path.join(stateDir, "electron"),
	};
	const installed = [delegientHome, ...["data", "running.json", "electron"].map((name) => path.join(delegientHome, name))];
	const fromTerminal = Boolean(env.DELEGIENT_SHELL_TERMINAL || env.DELEGIENT_SESSION_ID);
	const anotherCopys = (value: string) =>
		fromTerminal &&
		!isInside(stateDir === devDir ? path.join(devDir, "data") : stateDir, value) &&
		isInside(devDir, value) &&
		/^(run-|data$|running\.json$|electron$)/.test(path.relative(devDir, value).split(path.sep)[0] ?? "");

	let inherited = false;
	for (const key of PATH_KEYS) {
		const value = env[key]?.trim();
		if (!value) continue;
		const resolved = path.resolve(value);
		if (resolved === own[key] || !(installed.includes(resolved) || anotherCopys(resolved))) continue;
		if (key === "DELEGIENT_DATA_DIR" && env.DELEGIENT_DEV_REAL_DATA === "1") continue;
		delete env[key];
		inherited = true;
	}
	if (inherited) {
		delete env.DELEGIENT_PORT;
		delete env.DELEGIENT_APP_RUN_ID;
	}
	// The main checkout keeps main.ts's shared defaults.
	if (checkout.linked) {
		for (const key of PATH_KEYS) env[key] ||= own[key];
	}
	return {
		checkoutRoot: checkout.root,
		stateDir,
		runFile: env.DELEGIENT_RUN_FILE || own.DELEGIENT_RUN_FILE,
		portsDir: path.join(devDir, "ports"),
		preferredPort: checkout.linked ? null : MAIN_PORT,
	};
}

function answers(host: string, port: number): Promise<boolean> {
	return new Promise((resolve) => {
		const socket = net.connect({ host, port });
		const done = (value: boolean) => {
			socket.destroy();
			resolve(value);
		};
		socket.setTimeout(200, () => done(false));
		socket.once("connect", () => done(true));
		socket.once("error", () => done(false));
	});
}

// On macOS a loopback bind succeeds beside a server listening on every
// interface, so connecting is what finds that one. Only loopback is touched.
async function portIsFree(port: number): Promise<boolean> {
	if ((await answers("127.0.0.1", port)) || (await answers("::1", port))) return false;
	return new Promise((resolve) => {
		const server = net.createServer();
		server.once("error", () => resolve(false));
		server.listen(port, "127.0.0.1", () => server.close(() => resolve(true)));
	});
}

function runsOwnDaemon(instance: DevInstance, port: number): boolean {
	try {
		const info = JSON.parse(readFileSync(instance.runFile, "utf8")) as { pid?: number; port?: number };
		if (info.port !== port || !info.pid) return false;
		process.kill(info.pid, 0);
		return true;
	} catch {
		return false;
	}
}

// claimPort records the port for this checkout. Creating the file is atomic, so
// two copies launching at once cannot both take it; a claim whose checkout is
// gone is released.
function claimPort(instance: DevInstance, port: number): boolean {
	const claim = path.join(instance.portsDir, String(port));
	for (let attempt = 0; attempt < 2; attempt += 1) {
		try {
			writeFileSync(claim, instance.checkoutRoot, { flag: "wx" });
			return true;
		} catch (error) {
			if ((error as NodeJS.ErrnoException).code !== "EEXIST") throw error;
		}
		const owner = readFileSync(claim, "utf8");
		if (owner === instance.checkoutRoot) return true;
		if (!owner || existsSync(owner)) return false;
		rmSync(claim, { force: true });
	}
	return false;
}

// withPortsLock runs one claim at a time across processes, so two launches
// cannot both release a stale claim and take its port. The lock is a loopback
// port, which the system frees even when its holder is killed.
async function withPortsLock<T>(portsDir: string, run: () => Promise<T>): Promise<T> {
	const lockPort = 20_000 + (createHash("sha256").update(portsDir).digest().readUInt16BE(0) % 10_000);
	const deadline = Date.now() + LOCK_WAIT_MS;
	for (;;) {
		const server = net.createServer();
		const held = await new Promise<boolean>((resolve, reject) => {
			server.once("error", (error: NodeJS.ErrnoException) => (error.code === "EADDRINUSE" ? resolve(false) : reject(error)));
			server.listen(lockPort, "127.0.0.1", () => resolve(true));
		});
		if (held) {
			try {
				return await run();
			} finally {
				await new Promise((resolve) => server.close(resolve));
			}
		}
		if (Date.now() > deadline) {
			throw new AoError("DEV_PORT_LOCKED", `Port ${lockPort}, which guards the dev port claims, stayed busy.`);
		}
		await new Promise((resolve) => setTimeout(resolve, 25));
	}
}

// claimDevPort returns this checkout's daemon port: the one it had, if it is
// free or its own daemon holds it, else another free one. A port somebody else
// listens on is never returned, so startup never replaces their daemon.
export async function claimDevPort(instance: DevInstance, isFree: (port: number) => Promise<boolean> = portIsFree): Promise<number> {
	return withPortsLock(instance.portsDir, () => claimLocked(instance, isFree));
}

async function claimLocked(instance: DevInstance, isFree: (port: number) => Promise<boolean>): Promise<number> {
	mkdirSync(instance.portsDir, { recursive: true });
	mkdirSync(instance.stateDir, { recursive: true });
	const usable = async (port: number) => runsOwnDaemon(instance, port) || (await isFree(port));
	const mine = readdirSync(instance.portsDir).filter(
		(name) => readFileSync(path.join(instance.portsDir, name), "utf8") === instance.checkoutRoot,
	);
	for (const name of mine) {
		if (await usable(Number(name))) return Number(name);
		rmSync(path.join(instance.portsDir, name), { force: true });
	}
	const preferred = instance.preferredPort;
	if (preferred !== null && (await usable(preferred))) return preferred;
	for (let port = FIRST_PORT; port < FIRST_PORT + PORT_COUNT; port += 1) {
		if ((await isFree(port)) && claimPort(instance, port)) return port;
	}
	throw new AoError("DEV_PORT_UNAVAILABLE", `No free port for the dev daemon between ${FIRST_PORT} and ${FIRST_PORT + PORT_COUNT - 1}.`);
}
