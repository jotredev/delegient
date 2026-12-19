// Builds the desktop app from this checkout and installs it into /Applications.
//
// Usage: npm run app
//
// macOS only. The build has no Apple certificate, so the app is sealed with an
// ad-hoc signature after packaging: Electron's own ad-hoc signature breaks once
// the packager rewrites Info.plist. DELEGIENT_APP_DEST overrides the install path.
import { spawnSync } from "node:child_process";
import { existsSync, realpathSync, renameSync, rmSync, statSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const repoRoot = fileURLToPath(new URL("..", import.meta.url));
const installRoots = [".", "frontend", "packages/product-ui"];

// npm writes node_modules/.package-lock.json on every install. A lockfile newer
// than that marker (or a missing marker) means the dependencies are stale.
export function needsInstall(packageDir) {
	const lock = join(packageDir, "package-lock.json");
	const marker = join(packageDir, "node_modules", ".package-lock.json");
	if (!existsSync(lock)) return false;
	if (!existsSync(marker)) return true;
	return statSync(lock).mtimeMs > statSync(marker).mtimeMs;
}

export function packagedAppPath(frontendDir, arch) {
	return join(frontendDir, "out", `Delegient-darwin-${arch}`, "Delegient.app");
}

// Processes started from the installed bundle: the app, its helpers and its daemon.
export function runningFrom(bundlePath, psOutput) {
	const prefix = `${bundlePath}/`;
	return psOutput
		.split("\n")
		.map((line) => line.trim())
		.filter((line) => {
			const command = line.replace(/^\d+\s+/, "");
			return command.startsWith(prefix);
		});
}

function run(command, args, cwd) {
	const result = spawnSync(command, args, { cwd, stdio: "inherit" });
	if (result.status !== 0) {
		throw new Error(`${command} ${args.join(" ")} failed in ${cwd}`);
	}
}

function main() {
	if (process.platform !== "darwin") {
		throw new Error("npm run app installs the macOS app and only runs on macOS.");
	}
	const dest = process.env.DELEGIENT_APP_DEST || "/Applications/Delegient.app";

	const ps = spawnSync("ps", ["-axo", "pid=,command="], { encoding: "utf8" });
	if (runningFrom(dest, ps.stdout ?? "").length > 0) {
		throw new Error("Delegient is open. Quit it and run npm run app again.");
	}

	for (const dir of installRoots) {
		const packageDir = join(repoRoot, dir);
		if (needsInstall(packageDir)) {
			console.log(`Installing dependencies in ${dir}`);
			run("npm", ["ci", "--no-audit", "--no-fund"], packageDir);
		}
	}

	const frontendDir = join(repoRoot, "frontend");
	console.log("Building the app");
	run("npm", ["run", "package"], frontendDir);

	const built = packagedAppPath(frontendDir, process.arch);
	if (!existsSync(built)) {
		throw new Error(`The build finished but ${built} is missing.`);
	}
	run("codesign", ["--force", "--deep", "--sign", "-", built], repoRoot);
	run("codesign", ["--verify", "--deep", "--strict", built], repoRoot);

	// Copy next to the destination first so a failed copy never leaves it half-written.
	const staging = join(dirname(dest), ".Delegient.app.installing");
	rmSync(staging, { recursive: true, force: true });
	run("ditto", [built, staging], repoRoot);
	rmSync(dest, { recursive: true, force: true });
	renameSync(staging, dest);
	console.log(`Installed ${dest}. Open Delegient from Applications.`);
}

if (process.argv[1] && realpathSync(process.argv[1]) === fileURLToPath(import.meta.url)) {
	try {
		main();
	} catch (error) {
		console.error(error.message);
		process.exitCode = 1;
	}
}
