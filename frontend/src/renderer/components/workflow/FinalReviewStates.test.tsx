import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { ReactFlowProvider, type NodeProps } from "@xyflow/react";
import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { workflowDemoPlan, type WorkflowPlan } from "../../dev/workflow-demo-fixture";
import { buildWorkflowGraph, mapId } from "../../lib/workflow-graph";
import { installReactFlowDomMocks } from "../../test/react-flow-test-utils";
import { TooltipProvider } from "../ui/tooltip";
import { ReviewerPanel } from "./panel/ReviewerPanel";
import { ReviewerNode } from "./ReviewerNode";
import type { FlowNode } from "./WorkflowMapContext";

vi.mock("../../hooks/useWorkflowAgentDefaults", () => ({ useWorkflowAgentDefaults: () => ({}) }));
vi.mock("./panel/ReviewerFailureActions", () => ({ ReviewerFailureActions: () => <div data-testid="failure-actions" /> }));

type Status = NonNullable<WorkflowPlan["finalReview"]>["status"];
type PrState = NonNullable<WorkflowPlan["finalPr"]>["state"];
type Verdict = "approved" | "changes_requested" | "";

/** The plan the daemon would send for that review: runs make rounds, and only a round carries rules. */
function planWith(status: Status, prState: PrState, verdicts: Verdict[]): WorkflowPlan {
	const demo = workflowDemoPlan("midflight", "orch");
	const rounds = verdicts.map((verdict, i) => ({ ...demo.nodes[0]!.reviewer!.rounds[0]!, round: i + 1, runId: `run-${i}`, verdict }));
	return {
		...demo,
		finalPr: { ...demo.finalPr!, state: prState },
		finalReview: {
			...demo.finalReview!,
			status,
			rounds,
			ruleChecksAvailable: rounds.length > 0,
			failedAttempts: status === "failed" ? 3 : 0,
			...(status === "failed" ? { lastFailure: { reason: "timed_out" as const, at: new Date().toISOString() } } : {}),
		},
	};
}

beforeEach(() => installReactFlowDomMocks());

const asks = "The orchestrator asks for it when the final PR is ready";
const later = "once the final PR is open and ready";
const merged = "already merged";
const closed = "closed without merging";
const unreviewed = "The PR was not reviewed";

// Every state the one reviewer card goes through: its pill and note, what the panel says comes next,
// whether anything is asked of the person, and whether a retry is offered.
describe.each([
	["never requested", "no_pr", "open", [], "Not requested", asks, later, false],
	["being reviewed", "reviewing", "open", [], "Reviewing", "Reviewing round 1", "It is reviewing", false],
	["a new commit, during or after a review", "no_pr", "open", ["approved"], "Not requested", asks, later, false],
	["changes requested", "changes_requested", "open", ["changes_requested"], "Asked for changes", "", "the worker of each part fixes them", false],
	["approved", "approved", "open", ["approved"], "Approved", "", "yours to merge", false],
	["failed", "failed", "open", [], "Stuck", "", null, true],
	["approved, merged", "approved", "merged", ["approved"], "Approved", "", merged, false],
	["changes requested, merged", "changes_requested", "merged", ["changes_requested"], "Asked for changes", "", merged, false],
	["failed, merged", "failed", "merged", [], "No review", unreviewed, unreviewed, false],
	["never requested, merged", "no_pr", "merged", [], "No review", unreviewed, unreviewed, false],
	["approved, closed", "approved", "closed", ["approved"], "Approved", "", closed, false],
	["changes requested, closed", "changes_requested", "closed", ["changes_requested"], "Asked for changes", "", closed, false],
	["failed, closed", "failed", "closed", [], "No review", unreviewed, unreviewed, false],
	["never requested, closed", "no_pr", "closed", [], "No review", unreviewed, unreviewed, false],
] as const)("final review %s", (_name, status, prState, verdicts, pill, note, next, actionable) => {
	const plan = () => planWith(status, prState, [...verdicts]);

	it("draws the card", () => {
		const node = buildWorkflowGraph(plan(), "horizontal").nodes.find((n) => n.id === mapId.review)!;
		const props = { id: node.id, data: node.data, type: node.type, selected: false } as unknown as NodeProps<FlowNode>;
		render(
			<TooltipProvider>
				<ReactFlowProvider>
					<ReviewerNode {...props} />
				</ReactFlowProvider>
			</TooltipProvider>,
		);
		expect(document.querySelector("[data-workflow-status-label]")).toHaveTextContent(pill);
		expect(document.querySelector("[data-workflow-reviewer-note]")?.textContent ?? "").toBe(note);
		expect(screen.queryByRole("button", { name: "See what happened" }) !== null).toBe(actionable);
	});

	it("fills the panel", () => {
		render(
			<QueryClientProvider client={new QueryClient()}>
				<TooltipProvider>
					<ReviewerPanel layout="beside" onClose={vi.fn()} onSelect={vi.fn()} plan={plan()} />
				</TooltipProvider>
			</QueryClientProvider>,
		);
		if (next === null) expect(screen.queryByTestId("reviewer-next")).toBeNull();
		else expect(screen.getByTestId("reviewer-next")).toHaveTextContent(next);
		expect(screen.queryByTestId("failure-actions") !== null).toBe(actionable);
		expect(screen.queryByText(/predates project rules/)).toBeNull();
		if (verdicts.length > 0) expect(screen.getByTestId("reviewer-rounds")).toBeInTheDocument();
	});
});
