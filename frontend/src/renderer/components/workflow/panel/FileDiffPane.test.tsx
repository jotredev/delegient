import { render, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { demoFileDiff } from "../../../dev/workflow-demo-panels";
import type { LineComment } from "../../../lib/workflow-panel-model";
import { TooltipProvider } from "../../ui/tooltip";
import { FileDiffPane } from "./FileDiffPane";

const path = "backend/internal/auth/session_store.go";
const file = { path, status: "modified" as const, additions: 7, deletions: 1, binary: false, size: 1 };
const { patch } = demoFileDiff("midflight", "worker-43", path);
const comment = (over: Partial<LineComment>): LineComment => ({ id: "t", path, line: 25, author: "bot", body: "Keep it in the keychain.", resolved: false, isBot: true, round: null, ...over });

function show(comments: LineComment[], extra: { patch?: string; deferred?: string | null } = {}) {
	return render(
		<TooltipProvider>
			<FileDiffPane comments={comments} deferred={extra.deferred ?? null} file={file} headerAction={<span>action</span>} patch={extra.patch ?? patch} reviewerAgent="Codex" />
		</TooltipProvider>,
	);
}

describe("FileDiffPane", () => {
	it("renders the file header, its status in words and the header action", () => {
		show([]);
		expect(screen.getByText("Modified")).toBeInTheDocument();
		expect(screen.getByText(path)).toBeInTheDocument();
		expect(screen.getByText("action")).toBeInTheDocument();
		expect(screen.getAllByText(/json.Marshal/).length).toBeGreaterThan(0);
	});

	it("draws added and removed rows apart", () => {
		const { container } = show([]);
		expect(container.querySelectorAll("[data-row='add']").length).toBe(7);
		expect(container.querySelectorAll("[data-row='del']").length).toBe(1);
	});

	it("puts a reviewer comment right under its exact line", () => {
		const { container } = show([comment({})]);
		const row = container.querySelector("[data-comment-line='25']") as HTMLElement;
		expect(row).not.toBeNull();
		expect(row.previousElementSibling).toHaveTextContent("json.Marshal(sess)");
		expect(within(row).getByText("Reviewer · Codex")).toBeInTheDocument();
		expect(within(row).getByText("Unresolved")).toBeInTheDocument();
		expect(within(row).getByText("Keep it in the keychain.")).toBeInTheDocument();
	});

	it("shows the round and the resolved state when the daemon links the thread to a round", () => {
		show([comment({ round: 1, resolved: true })]);
		expect(screen.getByText("Reviewer · Codex · round 1")).toBeInTheDocument();
		expect(screen.getByText("Resolved")).toBeInTheDocument();
	});

	it("lists a comment on a line the patch does not show on top instead of dropping it", () => {
		const { container } = show([comment({ id: "far", line: 90, body: "Far away." })]);
		const orphans = screen.getByTestId("orphan-comments");
		expect(within(orphans).getByText("Far away.")).toBeInTheDocument();
		expect(container.querySelector("[data-comment-line]")).toBeNull();
	});

	it("ignores comments that belong to another file", () => {
		show([comment({ path: "other.go" })]);
		expect(screen.queryByTestId("reviewer-comment")).toBeNull();
	});

	it("says why a file is not shown", () => {
		show([], { patch: "", deferred: "binary" });
		expect(screen.getByText("Diff too large to show here. Open it in the editor.")).toBeInTheDocument();
	});

	it("says there is nothing to show for an empty patch", () => {
		show([], { patch: "" });
		expect(screen.getByText("There is nothing to show for this file.")).toBeInTheDocument();
	});
});
