import { mkdirSync, mkdtempSync, readFileSync, existsSync, writeFileSync, rmSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import { afterEach, describe, expect, it, vi } from "vitest";
import { migrateLegacyStateDir } from "./state-dir-migration";

const roots: string[] = [];
function home(): string {
	const dir = mkdtempSync(path.join(os.tmpdir(), "delegient-migrate-"));
	roots.push(dir);
	return dir;
}
afterEach(() => {
	for (const r of roots.splice(0)) rmSync(r, { recursive: true, force: true });
});

describe("migrateLegacyStateDir", () => {
	it("renames ~/.ao to ~/.delegient keeping contents", () => {
		const h = home();
		mkdirSync(path.join(h, ".ao", "data"), { recursive: true });
		writeFileSync(path.join(h, ".ao", "data", "x.db"), "db");
		expect(migrateLegacyStateDir({ env: {}, homedir: h })).toBe("migrated");
		expect(existsSync(path.join(h, ".ao"))).toBe(false);
		expect(readFileSync(path.join(h, ".delegient", "data", "x.db"), "utf8")).toBe("db");
	});

	it("is idempotent", () => {
		const h = home();
		mkdirSync(path.join(h, ".ao"));
		expect(migrateLegacyStateDir({ env: {}, homedir: h })).toBe("migrated");
		expect(migrateLegacyStateDir({ env: {}, homedir: h })).toBe("no-legacy-dir");
	});

	it("does nothing without a legacy dir", () => {
		expect(migrateLegacyStateDir({ env: {}, homedir: home() })).toBe("no-legacy-dir");
	});

	it("leaves both untouched and warns when both exist", () => {
		const h = home();
		mkdirSync(path.join(h, ".ao"));
		mkdirSync(path.join(h, ".delegient"));
		const warn = vi.fn();
		expect(migrateLegacyStateDir({ env: {}, homedir: h, warn })).toBe("both-exist");
		expect(warn).toHaveBeenCalledOnce();
		expect(existsSync(path.join(h, ".ao"))).toBe(true);
	});

	it.each(["DELEGIENT_DATA_DIR", "DELEGIENT_RUN_FILE"])("skips when %s is set", (name) => {
		const h = home();
		mkdirSync(path.join(h, ".ao"));
		expect(migrateLegacyStateDir({ env: { [name]: "/somewhere" }, homedir: h })).toBe("skipped-override");
		expect(existsSync(path.join(h, ".ao"))).toBe(true);
	});

	it("reports a failed rename without throwing", () => {
		const h = home();
		mkdirSync(path.join(h, ".ao"));
		const warn = vi.fn();
		const rename = () => {
			throw new Error("EXDEV");
		};
		expect(migrateLegacyStateDir({ env: {}, homedir: h, rename, warn })).toBe("failed");
		expect(warn).toHaveBeenCalledOnce();
	});
});
