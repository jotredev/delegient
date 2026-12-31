// `npm run app` (scripts/install-local-app.mjs) asks the open app to restart so it
// can replace the bundle. The request arrives only as the arguments of a second
// instance, which Electron's single-instance socket forwards between processes of
// the same user on this machine. The answer goes in a file beside running.json.
import { mkdirSync, renameSync, rmSync, writeFileSync } from "node:fs";
import path from "node:path";

export const LOCAL_UPDATE_RESTART_FLAG = "--delegient-update-restart=";
export const LOCAL_UPDATE_RESTART_FILE = "local-update-restart.json";

// "asking" means the quit waits on the user's answer about an unsent draft, the
// only state the script waits in without a time limit.
export type LocalUpdateRestartStatus = "accepted" | "asking" | "cancelled" | "quitting";

const REQUEST = /^([0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}):(\d{1,15})$/;

/** Whether these arguments belong to an `npm run app` restart request. */
export function isLocalUpdateRestartLaunch(argv: readonly string[]): boolean {
	return argv.some((value) => value.startsWith(LOCAL_UPDATE_RESTART_FLAG));
}

/**
 * The request id, unless it is malformed or past its deadline. A late request is
 * dropped: the script has stopped waiting, so nobody would reopen the app.
 */
export function parseLocalUpdateRestart(argv: readonly string[], now: number): string | undefined {
	const value = argv.find((entry) => entry.startsWith(LOCAL_UPDATE_RESTART_FLAG));
	const match = value?.slice(LOCAL_UPDATE_RESTART_FLAG.length).match(REQUEST);
	if (!match || Number(match[2]) < now) return undefined;
	return match[1];
}

export function writeLocalUpdateRestartStatus(stateDir: string, id: string, status: LocalUpdateRestartStatus): void {
	mkdirSync(stateDir, { recursive: true, mode: 0o750 });
	const target = path.join(stateDir, LOCAL_UPDATE_RESTART_FILE);
	const temporary = `${target}.tmp-${process.pid}`;
	writeFileSync(temporary, JSON.stringify({ id, status }), { mode: 0o600 });
	renameSync(temporary, target);
}

export function createLocalUpdateRestart(options: {
	stateDir(): string;
	now(): number;
	/** Quit the way a planned relaunch does, keeping agents alive. */
	quitKeepingAgents(): void;
	log(error: unknown): void;
}) {
	let pending: string | undefined;
	const write = (id: string, status: LocalUpdateRestartStatus) => {
		try {
			writeLocalUpdateRestartStatus(options.stateDir(), id, status);
			return true;
		} catch (error) {
			options.log(error);
			return false;
		}
	};
	const writeCancelled = (id: string) => {
		if (write(id, "cancelled")) return;
		// The script reads a missing answer as cancelled too.
		try {
			rmSync(path.join(options.stateDir(), LOCAL_UPDATE_RESTART_FILE), { force: true });
		} catch (error) {
			options.log(error);
		}
	};
	return {
		/** Handles a second instance's arguments; true when they were a restart request. */
		handleSecondInstance(argv: readonly string[]): boolean {
			if (!isLocalUpdateRestartLaunch(argv)) return false;
			const id = parseLocalUpdateRestart(argv, options.now());
			// Without an answer the script keeps the old app, so never quit
			// unannounced, nor when writing it took past the deadline.
			if (id && write(id, "accepted")) {
				if (parseLocalUpdateRestart(argv, options.now())) {
					pending = id;
					options.quitKeepingAgents();
				} else {
					writeCancelled(id);
				}
			}
			return true;
		},
		/**
		 * Shows the unsent-draft dialog and returns the button chosen. The script
		 * waits without a limit only while it is open.
		 */
		askAboutDraft(show: () => number): number {
			if (!pending) return show();
			// The script must know what the app is doing; otherwise stay (button 0).
			if (!write(pending, "asking")) return 0;
			const choice = show();
			return write(pending, "accepted") ? choice : 0;
		},
		/** The app is quitting for real. Only now may the script replace it. */
		confirmQuit(): void {
			if (pending) write(pending, "quitting");
		},
		/** The quit was cancelled. Returns true when it had come from a restart request. */
		cancel(): boolean {
			if (!pending) return false;
			writeCancelled(pending);
			pending = undefined;
			return true;
		},
	};
}
