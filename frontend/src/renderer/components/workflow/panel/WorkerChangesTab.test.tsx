import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { workflowDemoPlan } from "../../../dev/workflow-demo-fixture";
import { demoChanges, demoFileDiff, demoPrFiles, demoWorkerPrs } from "../../../dev/workflow-demo-panels";
import { TooltipProvider } from "../../ui/tooltip";

const { changes, diff, prs, prFiles } = vi.hoisted(() => ({ changes: vi.fn(), diff: vi.fn(), prs: vi.fn(), prFiles: vi.fn() }));
vi.mock("../../../lib/workflow-panel-queries", () => ({
	fetchWorkerChanges: changes,
	fetchWorkerFileDiff: diff,
	fetchWorkerPrs: prs,
	fetchWorkerPrFiles: prFiles,
	fetchFirstRequest: vi.fn().mockResolvedValue(null),
	workflowPanelKeys: {
		firstRequest: (id: string) => ["fr", id],
		scm: (id: string) => ["scm", id],
		changes: (id: string) => ["ch", id],
		prFiles: (id: string, number: number) => ["pf", id, number],
		fileDiff: (id: string, selection: { kind: string; sha?: string }, path: string) => ["fd", id, selection.kind, selection.sha ?? "", path],
	},
}));
vi.mock("./OpenInMenu", async (importOriginal) => ({
	...(await importOriginal<typeof import("./OpenInMenu")>()),
	OpenInMenu: (props: { path: string; line: number | null; deleted: boolean; sessionId: string }) => (
		<span data-deleted={String(props.deleted)} data-line={String(props.line)} data-session={props.sessionId} data-testid="open-in" />
	),
}));
vi.mock("../../../lib/bridge", () => ({ aoBridge: { app: { openExternal: vi.fn().mockResolvedValue(undefined) } } }));

import { WorkerChangesTab } from "./WorkerChangesTab";

const plan = workflowDemoPlan("midflight", "orch");
const nodeOf = (n: number) => plan.nodes.find((node) => node.subIssue.number === n) as (typeof plan.nodes)[number];

function show(n: number) {
	return render(
		<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
			<TooltipProvider>
				<WorkerChangesTab node={nodeOf(n)} plan={plan} />
			</TooltipProvider>
		</QueryClientProvider>,
	);
}

beforeEach(() => {
	vi.clearAllMocks();
	changes.mockImplementation(async (id: string) => ({ data: demoChanges("midflight", id, Date.now()), demo: false }));
	diff.mockImplementation(async (id: string, _selection: unknown, path: string) => ({ ...demoFileDiff("midflight", id, path), error: null }));
	prs.mockImplementation(async (id: string) => demoWorkerPrs("midflight", id, Date.now()));
	prFiles.mockImplementation(async (id: string) => demoPrFiles("midflight", id));
});

describe("WorkerChangesTab", () => {
	it("lists the files of every change and opens on the first file with a reviewer comment", async () => {
		show(43);
		const list = await screen.findByRole("listbox", { name: "Changed files" });
		expect(within(list).getAllByRole("option")).toHaveLength(5);
		const selected = within(list).getAllByRole("option").find((option) => option.getAttribute("aria-selected") === "true");
		expect(selected).toHaveTextContent("session_store.go");
		expect(selected).toHaveTextContent("Comments: 2");
		expect(await screen.findByTestId("file-diff")).toHaveTextContent("json.Marshal(sess)");
	});

	it("requests exactly one file's diff, and a new one only when the file changes", async () => {
		const user = userEvent.setup();
		show(43);
		await screen.findByTestId("file-diff");
		expect(diff).toHaveBeenCalledTimes(1);
		expect(diff.mock.calls[0]?.[2]).toBe("backend/internal/auth/session_store.go");
		await user.click(screen.getByRole("option", { name: /refresh\.go/ }));
		await screen.findByText("NeedsRefresh reports whether the session expires within the margin.", { exact: false });
		expect(diff).toHaveBeenCalledTimes(2);
		expect(diff.mock.calls[1]?.[2]).toBe("backend/internal/auth/refresh.go");
		await user.click(screen.getByRole("option", { name: /refresh\.go/ }));
		expect(diff).toHaveBeenCalledTimes(2);
	});

	it("shows the reviewer comment under line 25 and the other thread above the diff", async () => {
		show(43);
		const diffPane = await screen.findByTestId("file-diff");
		expect(await within(diffPane).findAllByTestId("reviewer-comment")).toHaveLength(2);
		expect(within(screen.getByTestId("orphan-comments")).getByText(/Añade un test de renovación/)).toBeInTheDocument();
		expect(diffPane.querySelector("[data-comment-line='25']")).not.toBeNull();
		expect(within(diffPane).getAllByText("Reviewer · Codex · round 1")).toHaveLength(2);
	});

	it("filters the files by commit and resets to the first file of the new list", async () => {
		const user = userEvent.setup();
		show(43);
		await screen.findByTestId("file-diff");
		await user.click(screen.getByRole("button", { name: "Choose which changes to see" }));
		await user.click(screen.getAllByRole("menuitemradio")[1] as HTMLElement);
		const options = within(screen.getByRole("listbox")).getAllByRole("option");
		expect(options).toHaveLength(1);
		expect(options[0]).toHaveTextContent("auth.ts");
		expect(options[0]).toHaveAttribute("aria-selected", "true");
		await vi.waitFor(() => expect(diff).toHaveBeenLastCalledWith("worker-43", { kind: "commit", sha: "e4d2b8a61f3c97055a2d8e4b0c6f1937a8d5b2e0" }, "frontend/src/renderer/lib/auth.ts"));
	});

	it("shows the uncommitted work, including a deleted file whose Open button is disabled", async () => {
		const user = userEvent.setup();
		show(43);
		await screen.findByTestId("file-diff");
		await user.click(screen.getByRole("button", { name: "Choose which changes to see" }));
		await user.click(screen.getAllByRole("menuitemradio")[4] as HTMLElement);
		const options = within(screen.getByRole("listbox")).getAllByRole("option");
		expect(options.map((option) => option.getAttribute("data-path"))).toEqual(["backend/internal/auth/old_token.go", "backend/internal/auth/refresh_test.go"]);
		expect(screen.getByTestId("open-in")).toHaveAttribute("data-deleted", "true");
		expect((await screen.findAllByText("Deleted")).length).toBeGreaterThan(0);
	});

	it("passes the first changed line to the open menu", async () => {
		show(43);
		await screen.findByTestId("file-diff");
		await vi.waitFor(() => expect(screen.getByTestId("open-in")).toHaveAttribute("data-line", "23"));
	});

	it("links a commit to GitHub from the pull request", async () => {
		const user = userEvent.setup();
		show(43);
		await screen.findByTestId("file-diff");
		await user.click(screen.getByRole("button", { name: "Choose which changes to see" }));
		await user.click(screen.getAllByRole("menuitemradio")[1] as HTMLElement);
		expect(screen.getByRole("button", { name: "View the commit on GitHub" })).toBeInTheDocument();
	});

	it("says the workspace is gone when the daemon cannot find it and the worker has no pull request", async () => {
		changes.mockResolvedValue({ data: null, demo: false });
		show(42);
		expect(await screen.findByText("This worker's workspace could not be found.")).toBeInTheDocument();
		expect(prFiles).not.toHaveBeenCalled();
	});

	it("says there are no changes yet for a worker that touched nothing", async () => {
		changes.mockImplementation(async (id: string) => ({ data: demoChanges("created", id, Date.now()), demo: false }));
		show(44);
		expect(await screen.findByText("No changes yet: this worker has not touched any file.")).toBeInTheDocument();
		expect(diff).not.toHaveBeenCalled();
	});

	it("says it could not load the changes when the read fails", async () => {
		changes.mockRejectedValue(new Error("boom"));
		show(43);
		expect(await screen.findByText("Could not load the changes.")).toBeInTheDocument();
	});

	it("uses the orchestrator session for the editor in the demo, where worker sessions do not exist", async () => {
		changes.mockImplementation(async (id: string) => ({ data: demoChanges("midflight", id, Date.now()), demo: true }));
		show(43);
		await screen.findByTestId("file-diff");
		expect(screen.getByTestId("open-in")).toHaveAttribute("data-session", "orch");
	});

	describe("when the workspace is gone and the worker has a pull request", () => {
		beforeEach(() => {
			changes.mockResolvedValue({ data: null, demo: false });
		});

		it("reads the changes from the pull request and says so", async () => {
			show(41);
			expect(await screen.findByText("These changes come from PR #56 on GitHub because this worker's workspace no longer exists.")).toBeInTheDocument();
			expect(prFiles).toHaveBeenCalledWith("worker-41", 56, "https://github.com/acme/app/pull/56");
			const options = within(await screen.findByRole("listbox", { name: "Changed files" })).getAllByRole("option");
			expect(options.map((option) => option.getAttribute("data-path"))).toEqual(["backend/internal/auth/oauth.go", "backend/internal/httpd/controllers/auth.go", "backend/internal/auth/oauth_test.go"]);
			expect(diff).not.toHaveBeenCalled();
		});

		it("shows the patch GitHub returned for the picked file and has no commit picker", async () => {
			const user = userEvent.setup();
			show(41);
			expect(await screen.findByTestId("file-diff")).toHaveTextContent("StartURL builds the provider redirect");
			expect(screen.queryByTestId("commit-picker")).not.toBeInTheDocument();
			expect(screen.queryByText("Uncommitted")).not.toBeInTheDocument();
			await user.click(screen.getByRole("option", { name: /oauth_test\.go/ }));
			expect(await screen.findByText("the provider rejected the code", { exact: false })).toBeInTheDocument();
			expect(prFiles).toHaveBeenCalledTimes(1);
		});

		it("disables Open in with the reason, and keeps the link to the PR on GitHub", async () => {
			show(41);
			await screen.findByTestId("file-diff");
			expect(screen.queryByTestId("open-in")).not.toBeInTheDocument();
			expect(within(screen.getByTestId("open-in-unavailable")).getByRole("button", { name: "Cannot open in an editor: this worker's workspace no longer exists." })).toBeDisabled();
			expect(screen.getByRole("button", { name: "View the PR on GitHub" })).toBeInTheDocument();
		});

		it("puts the reviewer's comments on their lines as it does for a worktree", async () => {
			changes.mockResolvedValue({ data: null, demo: false });
			show(43);
			const diffPane = await screen.findByTestId("file-diff");
			expect(await within(diffPane).findAllByTestId("reviewer-comment")).toHaveLength(2);
			expect(diffPane.querySelector("[data-comment-line='25']")).not.toBeNull();
		});

		it("says GitHub sent no patch for a file that has none, and warns when the PR has more files", async () => {
			prFiles.mockResolvedValue({ files: [{ path: "assets/logo.png", status: "modified", additions: 0, deletions: 0, patch: "", patchOmitted: true }], truncated: true });
			show(41);
			expect(await screen.findByText("GitHub does not send the diff of this file (it is binary or too large). See it on GitHub.")).toBeInTheDocument();
			expect(screen.getByText("This PR has more files than are shown here. See the rest on GitHub.")).toBeInTheDocument();
		});

		it("says it could not read the PR when GitHub fails, and shows no workspace message", async () => {
			prFiles.mockRejectedValue(new Error("boom"));
			show(41);
			expect(await screen.findByText("Could not read the PR's changes from GitHub.")).toBeInTheDocument();
			expect(screen.queryByText("This worker's workspace could not be found.")).not.toBeInTheDocument();
		});
	});
});
