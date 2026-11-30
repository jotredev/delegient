import { existsSync, renameSync } from "node:fs";
import os from "node:os";
import path from "node:path";

export type StateDirMigrationResult =
	| "skipped-override"
	| "no-legacy-dir"
	| "migrated"
	| "both-exist"
	| "failed";

export type StateDirMigrationDeps = {
	env?: NodeJS.ProcessEnv;
	homedir?: string;
	exists?: (p: string) => boolean;
	rename?: (from: string, to: string) => void;
	warn?: (message: string) => void;
};

/**
 * Moves the legacy `~/.ao` state directory to `~/.delegient` with one atomic
 * rename. Must run before Electron's `userData` is pinned to
 * `~/.delegient/electron`, because that creates `~/.delegient`.
 *
 * Skipped when DELEGIENT_DATA_DIR or DELEGIENT_RUN_FILE overrides the location.
 * Idempotent: when both directories exist nothing is touched and a warning is
 * logged. The daemon performs the same rename for CLI-only users.
 */
export function migrateLegacyStateDir(deps: StateDirMigrationDeps = {}): StateDirMigrationResult {
	const env = deps.env ?? process.env;
	const exists = deps.exists ?? existsSync;
	const rename = deps.rename ?? renameSync;
	const warn = deps.warn ?? ((message: string) => console.warn(message));
	if (env.DELEGIENT_DATA_DIR?.trim() || env.DELEGIENT_RUN_FILE?.trim()) return "skipped-override";
	const home = deps.homedir ?? os.homedir();
	const legacy = path.join(home, ".ao");
	const target = path.join(home, ".delegient");
	if (!exists(legacy)) return "no-legacy-dir";
	if (exists(target)) {
		warn(`Both ${legacy} and ${target} exist; leaving ${legacy} untouched. Move or remove one of them.`);
		return "both-exist";
	}
	try {
		rename(legacy, target);
		return "migrated";
	} catch (err) {
		warn(`Could not move ${legacy} to ${target}: ${err instanceof Error ? err.message : String(err)}`);
		return "failed";
	}
}
