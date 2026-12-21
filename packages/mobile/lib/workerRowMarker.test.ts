import { describe, expect, it } from "vitest";
import type { DashboardSession } from "./api";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { getDisplayStatusPresentation } from "../../product-ui/src/session-presentation";
import { workerRowAccessibilityLabel } from "./workerRowPullRequest";
import { workerRowIndicator } from "./workerRowMarker";

function session(overrides: Partial<DashboardSession>): DashboardSession {
	return {
		id: "s1", projectId: "p1", status: "idle", mode: "agent", branch: null, issueId: null, issueTitle: null,
		userPrompt: null, displayName: null, summary: null, createdAt: "", lastActivityAt: "",
		...overrides,
	} as DashboardSession;
}

// The desktop sidebar's rule (getSessionRowIndicator): a lattice while working,
// an icon only for what asks something of the user, nothing (a quiet ring) else.
describe("workerRowIndicator", () => {
	it.each<[Partial<DashboardSession>, ReturnType<typeof workerRowIndicator>]>([
		[{ status: "working", activity: "active" }, "working"],
		[{ status: "spawning" }, "working"],
		[{ provisionState: "provisioning", status: "idle", activity: "idle" }, "working"],
		// Working wins over a PR that needs attention.
		[{ activity: "active", status: "ci_failed" }, "working"],
		[{ status: "needs_input", activity: "waiting_input" }, "attention"],
		[{ status: "idle", activity: "blocked" }, "attention"],
		[{ status: "ci_failed", kanbanColumn: "needs_review" }, "attention"],
		[{ status: "pr_open", kanbanColumn: "needs_review", displayStatus: "Merge conflicts" }, "attention"],
		[{ status: "review_pending", kanbanColumn: "validating", displayStatus: "Awaiting review" }, null],
		[{ status: "pr_open", kanbanColumn: "needs_review", displayStatus: "Your review" }, "review"],
		[{ status: "pr_open", kanbanColumn: "needs_review", displayStatus: "Review failed" }, "review"],
		[{ status: "commented", kanbanColumn: "needs_review", displayStatus: "Commented" }, "review"],
		[{ status: "pr_open", kanbanColumn: "validating", displayStatus: "Checking" }, null],
		[{ status: "pr_open", kanbanColumn: "validating", displayStatus: "Reviewing" }, null],
		[{ status: "pr_open", kanbanColumn: "validating", displayStatus: "Retrying review" }, null],
		[{ status: "draft", kanbanColumn: "needs_review", displayStatus: "Draft" }, null],
		[{ status: "mergeable", kanbanColumn: "ready", displayStatus: "Mergeable" }, "ready"],
		[{ status: "merged", kanbanColumn: "ready", displayStatus: "Merged" }, "merged"],
		[{ status: "idle", activity: "idle", kanbanColumn: "building" }, null],
		[{ status: "terminated", isTerminated: true, activity: "active" }, null],
	])("%o → %s", (overrides, expected) => {
		expect(workerRowIndicator(session(overrides))).toBe(expected);
	});
});

describe("status vocabulary", () => {
	it("keeps no reference to the removed Review scheduled status", () => {
		const here = readFileSync(fileURLToPath(new URL("./workerRowMarker.ts", import.meta.url)), "utf8");
		expect(here).not.toContain("Review scheduled");
	});

	it("shows an amber review marker exactly where the person acts", () => {
		for (const display of ["Your review", "Review failed", "Commented"]) {
			expect(workerRowIndicator(session({ kanbanColumn: "needs_review", displayStatus: display }))).toBe("review");
			// The status alone decides, not the column it arrived with.
			expect(workerRowIndicator(session({ status: "pr_open", displayStatus: display }))).toBe("review");
		}
	});

	it("gives Checking a label", () => {
		expect(getDisplayStatusPresentation("Checking")?.labelKey).toBeTruthy();
		expect(workerRowAccessibilityLabel({ title: "t", project: "p", indicator: null, displayStatus: "Checking", statusLabel: "PR open", pr: null, updated: "", unreachable: false })).toContain("Checking");
	});
});
