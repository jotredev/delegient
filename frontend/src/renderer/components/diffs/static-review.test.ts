import { parsePatchFiles } from "@pierre/diffs";
import { describe, expect, it } from "vitest";
import type { PrRemoteFile } from "../../lib/workflow-panel-model";
import { buildStaticReview, staticPatchFor } from "./static-review";

const file = (overrides: Partial<PrRemoteFile>): PrRemoteFile => ({ path: "src/a.ts", status: "modified", additions: 1, deletions: 1, patch: "@@ -1 +1 @@\n-a\n+b", ...overrides });
const parse = (overrides: Partial<PrRemoteFile>) => parsePatchFiles(staticPatchFor(file(overrides)) as string, "k", true).flatMap((entry) => entry.files);

describe("staticPatchFor", () => {
	it("adds headers the diff parser reads for a modified file", () => {
		expect(staticPatchFor(file({}))).toBe("diff --git a/src/a.ts b/src/a.ts\n--- a/src/a.ts\n+++ b/src/a.ts\n@@ -1 +1 @@\n-a\n+b\n");
		expect(parse({})).toMatchObject([{ name: "src/a.ts", type: "change" }]);
	});

	it("marks added and removed files", () => {
		expect(parse({ status: "added", patch: "@@ -0,0 +1 @@\n+b" })).toMatchObject([{ name: "src/a.ts", type: "new" }]);
		expect(parse({ status: "deleted", patch: "@@ -1 +0,0 @@\n-a" })).toMatchObject([{ name: "src/a.ts", type: "deleted" }]);
	});

	it("keeps both names of a rename, spaces included", () => {
		expect(parse({ status: "renamed", path: "src/new name.ts", previousPath: "src/old name.ts" })).toMatchObject([{ name: "src/new name.ts", prevName: "src/old name.ts", type: "rename-changed" }]);
	});

	it("uses a patch that already carries its file headers as it comes", () => {
		const headed = "diff --git a/src/a.ts b/src/a.ts\n--- a/src/a.ts\n+++ b/src/a.ts\n@@ -1 +1 @@\n-a\n+b";
		expect(staticPatchFor(file({ patch: headed }))).toBe(`${headed}\n`);
		expect(parse({ patch: headed })).toMatchObject([{ name: "src/a.ts", type: "change" }]);
	});

	it("has no patch when GitHub left it out", () => {
		expect(staticPatchFor(file({ patchOmitted: true }))).toBeNull();
		expect(staticPatchFor(file({ patch: "" }))).toBeNull();
	});
});

describe("buildStaticReview", () => {
	it("fingerprints each file by its patch, so a re-pushed file is no longer marked viewed", () => {
		const fingerprint = (patch: string) => buildStaticReview([file({ patch })], "pr-1").target.files?.[0].fileFingerprint;
		expect(fingerprint("@@ -1 +1 @@\n-a\n+b")).toBe(fingerprint("@@ -1 +1 @@\n-a\n+b"));
		expect(fingerprint("@@ -1 +1 @@\n-a\n+c")).not.toBe(fingerprint("@@ -1 +1 @@\n-a\n+b"));
	});
});
