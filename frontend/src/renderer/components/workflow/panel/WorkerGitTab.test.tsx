import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { workflowDemoPlan } from "../../../dev/workflow-demo-fixture";
import { demoChanges, demoWorkerPrs } from "../../../dev/workflow-demo-panels";
import { TooltipProvider } from "../../ui/tooltip";

const { changes, prs, openExternal } = vi.hoisted(() => ({ changes: vi.fn(), prs: vi.fn(), openExternal: vi.fn() }));
vi.mock("../../../lib/workflow-panel-queries", () => ({
	fetchWorkerChanges: changes,
	fetchWorkerPrs: prs,
	workflowPanelKeys: { scm: (id: string) => ["scm", id], changes: (id: string) => ["ch", id] },
}));
vi.mock("../../../lib/bridge", () => ({ aoBridge: { app: { openExternal } } }));

import { WorkerGitTab } from "./WorkerGitTab";

const plan = workflowDemoPlan("midflight", "orch");
const nodeOf = (n: number) => plan.nodes.find((node) => node.subIssue.number === n) as (typeof plan.nodes)[number];

function show(node: (typeof plan.nodes)[number]) {
	return render(
		<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
			<TooltipProvider>
				<WorkerGitTab node={node} plan={plan} />
			</TooltipProvider>
		</QueryClientProvider>,
	);
}

beforeEach(() => {
	vi.clearAllMocks();
	changes.mockImplementation(async (id: string) => ({ data: demoChanges("midflight", id, Date.now()), demo: false }));
	prs.mockImplementation(async (id: string) => demoWorkerPrs("midflight", id, Date.now()));
	openExternal.mockResolvedValue(undefined);
});

describe("WorkerGitTab", () => {
	it("shows the branch, where it comes from, its numbers and its push state (merged #41)", async () => {
		show(nodeOf(41));
		expect(screen.getByText("orchestrator/sub-41/root")).toBeInTheDocument();
		expect(screen.getByText("comes from")).toBeInTheDocument();
		expect(screen.getAllByText("feat/40-login-social").length).toBeGreaterThan(0);
		expect(screen.getByText("Commits on the branch").previousElementSibling).toHaveTextContent("2");
		expect(screen.getByTestId("git-push-state")).toHaveTextContent("Last push:");
		expect(screen.getByText("Merged")).toBeInTheDocument();
		expect(await screen.findByText("Añadir los endpoints de inicio y vuelta de OAuth")).toBeInTheDocument();
	});

	it("fails the review condition and says what is missing while changes are requested (#43)", async () => {
		const node = nodeOf(43);
		show({ ...node, pr: { ...(node.pr as NonNullable<typeof node.pr>), integrable: { approved: false, checksRan: true, ci: true, noConflicts: true } } });
		const states = within(screen.getByText("Pull request").closest("section") as HTMLElement).getAllByRole("listitem").map((row) => row.getAttribute("data-state"));
		expect(states).toEqual(["ok", "no", "ok"]);
		expect(screen.getByText("Missing: reviewer approval.")).toBeInTheDocument();
		expect(screen.getByTestId("git-push-state")).toHaveTextContent("Commits not pushed yet: 1");
		await vi.waitFor(() => expect(screen.getByTestId("git-push-state")).toHaveTextContent("Uncommitted changes: 2"));
	});

	it("says nothing was pushed when the remote branch does not exist (#42)", () => {
		show(nodeOf(42));
		expect(screen.getByTestId("git-push-state")).toHaveTextContent("Nothing pushed yet");
		expect(screen.getByText("It has not opened the PR yet. It will open it against the issue branch when done.")).toBeInTheDocument();
		expect(screen.getByText("None pushed yet.")).toBeInTheDocument();
	});

	it("says it has no branch when the worker has not started (#44)", () => {
		show(nodeOf(44));
		expect(screen.getByText("It has no branch yet: it has not started.")).toBeInTheDocument();
		expect(changes).not.toHaveBeenCalled();
	});

	it("is honest about pushes when the daemon sends no git facts", () => {
		show({ ...nodeOf(41), git: undefined });
		expect(screen.getByTestId("git-push-state")).toHaveTextContent("Delegient does not store when it last pushed yet.");
		expect(screen.queryByText("Commits on the branch")).toBeNull();
	});

	it("opens the PR and a commit on GitHub", async () => {
		const user = userEvent.setup();
		show(nodeOf(41));
		await user.click(screen.getByRole("button", { name: "View the PR on GitHub" }));
		expect(openExternal).toHaveBeenCalledWith("https://github.com/acme/app/pull/56");
		await user.click(await screen.findByRole("button", { name: /View the commit on GitHub: 9b21d4e/ }));
		expect(openExternal).toHaveBeenLastCalledWith("https://github.com/acme/app/commit/9b21d4e7a3c05f1b8d2e6a94c70f3b15de8a2c61");
	});
});
