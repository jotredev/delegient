import assert from "node:assert/strict";
import { mkdirSync, mkdtempSync, rmSync, utimesSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";

import { needsInstall, packagedAppPath, runningFrom } from "./install-local-app.mjs";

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

test("finds the app, its helpers and its daemon running from the installed bundle", () => {
	const ps = [
		"  101 /Applications/Delegient.app/Contents/MacOS/Delegient",
		"  102 /Applications/Delegient.app/Contents/Frameworks/Delegient Helper.app/Contents/MacOS/Delegient Helper --type=gpu",
		"  103 /Applications/Delegient.app/Contents/Resources/daemon/delegient serve",
		"  104 /Applications/Delegient.app.old/Contents/MacOS/Delegient",
		"  105 /Users/me/repo/frontend/node_modules/electron/dist/Electron.app/Contents/MacOS/Electron .",
		"  106 grep /Applications/Delegient.app/",
	].join("\n");
	assert.deepEqual(
		runningFrom("/Applications/Delegient.app", ps).map((line) => line.split(" ")[0]),
		["101", "102", "103"],
	);
	assert.deepEqual(runningFrom("/Applications/Delegient.app", "  105 /usr/bin/true\n"), []);
});
