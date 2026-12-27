import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { workflowDemoPlan } from "../../../dev/workflow-demo-fixture";
import { demoChanges, demoPrFiles, demoWorkerPrs } from "../../../dev/workflow-demo-panels";
import { TooltipProvider } from "../../ui/tooltip";

const { changes, prs, prFiles, explorer } = vi.hoisted(() => ({ changes: vi.fn(), prs: vi.fn(), prFiles: vi.fn(), explorer: vi.fn() }));
vi.mock("../../../lib/workflow-panel-queries", () => ({
	fetchWorkerChanges: changes,
	fetchWorkerPrs: prs,
	fetchWorkerPrFiles: prFiles,
	workflowPanelKeys: {
		scm: (id: string) => ["scm", id],
		changes: (id: string) => ["ch", id],
		prFiles: (id: string, number: number) => ["pf", id, number],
	},
}));
vi.mock("../../../hooks/useWorkspaceQuery", () => ({ useWorkspaceQuery: () => ({ data: [{ id: workflowDemoPlan("midflight", "orch").projectId, kind: "single_repo" }] }) }));
vi.mock("../../SessionFileExplorer", () => ({
	SessionFileExplorer: (props: Record<string, unknown>) => {
		explorer(props);
		return <div data-testid="explorer" />;
	},
}));
vi.mock("./OpenInMenu", async (importOriginal) => ({
	...(await importOriginal<typeof import("./OpenInMenu")>()),
	OpenInMenu: (props: { path?: string; sessionId: string }) => <span data-path={props.path ?? ""} data-session={props.sessionId} data-testid="open-in" />,
}));
vi.mock("../../../lib/bridge", () => ({ aoBridge: { app: { openExternal: vi.fn().mockResolvedValue(undefined) } } }));

import { WorkerChangesTab } from "./WorkerChangesTab";

const plan = workflowDemoPlan("midflight", "orch");
const nodeOf = (n: number) => plan.nodes.find((node) => node.subIssue.number === n) as (typeof plan.nodes)[number];

function show(n: number, onOpenFile = vi.fn()) {
	render(
		<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
			<TooltipProvider>
				<WorkerChangesTab node={nodeOf(n)} onOpenFile={onOpenFile} plan={plan} />
			</TooltipProvider>
		</QueryClientProvider>,
	);
	return onOpenFile;
}

const explorerProps = () => explorer.mock.lastCall?.[0];

beforeEach(() => {
	vi.clearAllMocks();
	changes.mockImplementation(async (id: string) => ({ data: demoChanges("midflight", id, Date.now()), demo: false }));
	prs.mockImplementation(async (id: string) => demoWorkerPrs("midflight", id, Date.now()));
	prFiles.mockImplementation(async (id: string) => demoPrFiles("midflight", id));
});

describe("WorkerChangesTab", () => {
	it("shows the session's Files view of the worker, with the reviewer's comments and Open in", async () => {
		show(43);
		await screen.findByTestId("explorer");
		await vi.waitFor(() => expect(explorerProps().reviewerComments.length).toBeGreaterThan(0));
		expect(explorerProps()).toMatchObject({ sessionId: "worker-43", checkedOutBranch: nodeOf(43).branch, projectKind: "single_repo", reviewerAgent: "Codex" });
		expect(explorerProps().staticReview).toBeUndefined();
		expect(screen.getByTestId("open-in")).toHaveAttribute("data-session", "worker-43");
		expect(screen.getByTestId("open-in")).toHaveAttribute("data-path", "");
	});

	it("opens files in the centre as the worker's", async () => {
		const onOpenFile = show(43);
		await screen.findByTestId("explorer");
		explorerProps().onOpenFile("a.go", { mode: "diff" });
		expect(onOpenFile).toHaveBeenCalledWith("a.go", { mode: "diff", sessionId: "worker-43" });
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
		expect(explorer).not.toHaveBeenCalled();
	});

	it("says it could not load the changes when the read fails", async () => {
		changes.mockRejectedValue(new Error("boom"));
		show(43);
		expect(await screen.findByText("Could not load the changes.")).toBeInTheDocument();
	});

	it("reviews the demo PR's patches in the demo, which has no daemon to read a worktree", async () => {
		changes.mockImplementation(async (id: string) => ({ data: demoChanges("midflight", id, Date.now()), demo: true }));
		show(43);
		await screen.findByTestId("explorer");
		expect(explorerProps().staticReview.staticPatches.size).toBeGreaterThan(0);
		expect(explorerProps().onOpenFile).toBeUndefined();
		expect(screen.queryByText(/These changes come from PR/)).not.toBeInTheDocument();
	});

	describe("when the workspace is gone and the worker has a pull request", () => {
		beforeEach(() => {
			changes.mockResolvedValue({ data: null, demo: false });
		});

		it("reviews the PR's patches and says where they come from, with local actions disabled", async () => {
			show(41);
			expect(await screen.findByText("These changes come from PR #56 on GitHub because this worker's workspace no longer exists.")).toBeInTheDocument();
			expect(prFiles).toHaveBeenCalledWith("worker-41", 56, "https://github.com/acme/app/pull/56");
			await screen.findByTestId("explorer");
			expect([...explorerProps().staticReview.staticPatches.keys()]).toEqual(["backend/internal/auth/oauth.go", "backend/internal/httpd/controllers/auth.go", "backend/internal/auth/oauth_test.go"]);
			expect(explorerProps().localFilesUnavailableReason).toBe("No local files: this worker's workspace no longer exists.");
			expect(explorerProps().commentsUnavailableReason).toBe("Cannot comment: this worker's workspace no longer exists, so it cannot act on comments.");
			expect(within(screen.getByTestId("open-in-unavailable")).getByRole("button")).toBeDisabled();
			await userEvent.setup().click(screen.getByRole("button", { name: "View the PR on GitHub" }));
		});

		it("warns when the PR has more files than shown", async () => {
			prFiles.mockResolvedValue({ files: [{ path: "a.png", status: "modified", additions: 0, deletions: 0, patch: "", patchOmitted: true }], truncated: true });
			show(41);
			expect(await screen.findByText("This PR has more files than are shown here. See the rest on GitHub.")).toBeInTheDocument();
		});

		it("says it could not read the PR when GitHub fails, and shows no workspace message", async () => {
			prFiles.mockRejectedValue(new Error("boom"));
			show(41);
			expect(await screen.findByText("Could not read the PR's changes from GitHub.")).toBeInTheDocument();
			expect(screen.queryByText("This worker's workspace could not be found.")).not.toBeInTheDocument();
		});
	});
});
