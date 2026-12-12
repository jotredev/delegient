import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { workflowDemoPlan } from "../../../dev/workflow-demo-fixture";
import { demoPlanTime } from "../../../dev/workflow-demo-panels";
import { TooltipProvider } from "../../ui/tooltip";

const { planTime } = vi.hoisted(() => ({ planTime: vi.fn() }));
vi.mock("../../../lib/workflow-panel-queries", () => ({
	fetchWorkflowPlanTime: planTime,
	workflowPanelKeys: { planTime: (id: string) => ["pt", id] },
}));

import { IssueWorkersTab } from "./IssueWorkersTab";

const plan = workflowDemoPlan("midflight", "orch");

function show() {
	const onSelect = vi.fn();
	render(
		<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
			<TooltipProvider>
				<IssueWorkersTab onSelect={onSelect} plan={plan} />
			</TooltipProvider>
		</QueryClientProvider>,
	);
	return onSelect;
}

const row = (number: number) => screen.getByRole("button", { name: new RegExp(`^Open #${number},`) });

beforeEach(() => {
	vi.clearAllMocks();
	planTime.mockImplementation(async () => demoPlanTime("midflight", Date.now()));
});

describe("IssueWorkersTab", () => {
	it("lists every sub-issue with its state, its worker and its reviewer", () => {
		show();
		expect(screen.getAllByRole("button", { name: /^Open #4\d,/ })).toHaveLength(4);
		expect(row(41)).toHaveTextContent("Integrated");
		expect(row(41)).toHaveTextContent("Worker · Claude Code");
		expect(row(41)).toHaveTextContent("Reviewer · Codex: Approved");
		expect(row(43)).toHaveTextContent("Reviewer · Codex: Asked for changes");
		expect(row(42)).toHaveTextContent("Worker · Codex");
		expect(row(42)).toHaveTextContent("Reviewer: Waits for the PR");
	});

	it("leaves out the reviewer of an e2e sub-issue, and says «queued» instead of a clock for one that has not started", () => {
		show();
		expect(row(44)).not.toHaveTextContent("Reviewer");
		expect(within(row(44)).getByTestId("worker-row-time")).toHaveTextContent("queued");
		expect(within(row(41)).getByTestId("worker-row-time")).toHaveTextContent(/\d+h \d+m \d+s|\d+m \d+s/);
	});

	it("runs a clock only for a worker that is working, and stops it for a stopped one", async () => {
		show();
		await screen.findAllByTestId("worker-row-time");
		await vi.waitFor(() => expect(planTime).toHaveBeenCalled());
		const live = (n: number) => within(row(n)).getByTestId("worker-row-time").querySelector("[data-live]")?.getAttribute("data-live");
		expect(live(41)).toBe("false");
		expect(live(43)).toBe("true");
	});

	it("opens the worker of the row that is clicked", async () => {
		const onSelect = show();
		await userEvent.click(row(43));
		expect(onSelect).toHaveBeenCalledWith({ nodeId: "worker:node-43" });
	});
});
