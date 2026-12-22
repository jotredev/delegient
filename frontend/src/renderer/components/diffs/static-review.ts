import type { ReviewTarget } from "../../hooks/useSessionWorkspaceFiles";
import { CHECKED_OUT_BRANCH } from "../../lib/files-review-selection";
import { prFilesToSummaries, type PrRemoteFile } from "../../lib/workflow-panel-model";

/** A review read from patches already in hand (a pull request on GitHub), with no worktree behind it. */
export type StaticReview = {
	target: ReviewTarget;
	/** Keyed by file path; null when there is no patch to show. */
	staticPatches: ReadonlyMap<string, string | null>;
};

/** GitHub's patch is hunks only, so this adds the file headers a patch parser needs. Null when there is no patch. */
export function staticPatchFor(file: PrRemoteFile): string | null {
	if (file.patchOmitted || !file.patch) return null;
	// A patch that already carries its file headers is used as it comes.
	if (file.patch.startsWith("diff --git ")) return file.patch.endsWith("\n") ? file.patch : `${file.patch}\n`;
	const from = file.previousPath || file.path;
	// Git ends a ---/+++ name holding a space with a tab, so it isn't read as a timestamp.
	const name = (prefix: string, path: string) => `${prefix}/${path}${path.includes(" ") ? "\t" : ""}`;
	const header = [`diff --git a/${from} b/${file.path}`];
	if (file.status === "added") header.push("new file mode 100644");
	if (file.status === "deleted") header.push("deleted file mode 100644");
	// The parser only reads a rename off its similarity line; the figure itself is unused.
	if (from !== file.path) header.push("similarity index 50%", `rename from ${from}`, `rename to ${file.path}`);
	header.push(`--- ${file.status === "added" ? "/dev/null" : name("a", from)}`);
	header.push(`+++ ${file.status === "deleted" ? "/dev/null" : name("b", file.path)}`);
	return `${header.join("\n")}\n${file.patch.endsWith("\n") ? file.patch : `${file.patch}\n`}`;
}

/** FNV-1a: stable across reloads, so a viewed mark survives until the patch changes. */
export function patchHash(text: string): string {
	let hash = 0x811c9dc5;
	for (let index = 0; index < text.length; index++) hash = Math.imul(hash ^ text.charCodeAt(index), 0x01000193);
	return `${text.length}-${(hash >>> 0).toString(36)}`;
}

/** `key` names the review (e.g. the PR): viewed marks are stored under it. */
export function buildStaticReview(files: readonly PrRemoteFile[], key: string): StaticReview {
	const staticPatches = new Map(files.map((file) => [file.path, staticPatchFor(file)]));
	const summaries = prFilesToSummaries(files).map((summary) => ({
		...summary,
		// Without a patch, the line counts are all that says the file changed.
		fileFingerprint: patchHash(staticPatches.get(summary.path) ?? `${summary.status}:${summary.additions}:${summary.deletions}`),
	}));
	return {
		target: {
			key: `static:${key}`,
			branch: CHECKED_OUT_BRANCH,
			changes: { kind: "combined" },
			scope: "combined",
			selectionKey: `static:${key}`,
			files: summaries,
			openable: false,
			state: "ready",
		},
		staticPatches,
	};
}
