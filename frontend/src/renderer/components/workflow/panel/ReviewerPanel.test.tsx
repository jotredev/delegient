import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { workflowDemoPlan } from "../../../dev/workflow-demo-fixture";
import { TooltipProvider } from "../../ui/tooltip";

vi.mock("../../../hooks/useWorkflowAgentDefaults", () => ({ useWorkflowAgentDefaults: () => ({}) }));
vi.mock("./ReviewerFailureActions", () => ({
	ReviewerFailureActions: (props: { workerSessionId: string }) => <div data-testid="failure-actions">{props.workerSessionId}</div>,
}));

import { ReviewerPanel } from "./ReviewerPanel";

const plan = workflowDemoPlan("midflight", "orch", { failedReviewer: true });
const nodeOf = (number: number) => plan.nodes.find((n) => n.subIssue.number === number) as (typeof plan.nodes)[number];
type Node = (typeof plan.nodes)[number];

function show(node: Node, onSelect = vi.fn()) {
	render(
		<QueryClientProvider client={new QueryClient()}>
			<TooltipProvider>
				<ReviewerPanel layout="beside" node={node} onClose={vi.fn()} onSelect={onSelect} plan={plan} />
			</TooltipProvider>
		</QueryClientProvider>,
	);
	return onSelect;
}

const rule = (text: string) => screen.getByText(text).closest("li") as HTMLElement;

describe("ReviewerPanel", () => {
	it("shows an approved review: who reviews whom, the round, and every rule met", () => {
		show(nodeOf(41));
		const panel = screen.getByTestId("workflow-detail-panel");
		expect(panel).toHaveTextContent("Review of #41");
		expect(panel).toHaveTextContent("Reviewer · Codex");
		expect(panel).toHaveTextContent("gpt-5-codex");
		expect(panel).toHaveTextContent("Reviews Worker · Claude Code");
		const rounds = within(screen.getByTestId("reviewer-rounds")).getAllByRole("listitem");
		expect(rounds).toHaveLength(1);
		expect(rounds[0]).toHaveTextContent("Round 1 · 9b21d4e");
		expect(rounds[0]).toHaveTextContent("Approved");
		expect(rounds[0]).toHaveTextContent("Los endpoints cumplen el contrato");
		expect(screen.getByTestId("rules-intro")).toHaveTextContent("It checked them one by one");
		const rules = within(screen.getByTestId("reviewer-rules")).getAllByRole("listitem");
		expect(rules).toHaveLength(4);
		expect(rules.every((row) => row.getAttribute("data-state") === "ok")).toBe(true);
		expect(rules[0]).toHaveTextContent("AGENTS.md · line 12");
		expect(screen.getByTestId("reviewer-next")).toHaveTextContent("Approved and already integrated");
	});

	it("shows the round that asked for changes, one failing rule and what happens next (#43)", () => {
		show(nodeOf(43));
		expect(screen.getByTestId("reviewer-rounds")).toHaveTextContent("Asked for changes");
		expect(screen.getByTestId("reviewer-rounds")).toHaveTextContent("llavero del sistema");
		expect(screen.getByTestId("reviewer-next")).toHaveTextContent("they go back to the worker");
		const failed = rule("Ningún secreto se guarda en texto plano");
		expect(failed).toHaveAttribute("data-state", "no");
		expect(failed).toHaveTextContent("Not met");
		expect(within(screen.getByTestId("reviewer-rules")).getAllByRole("listitem").filter((row) => row.getAttribute("data-state") === "no")).toHaveLength(1);
	});

	it("says it waits for the PR and lists no rules before any round (#42)", () => {
		show(nodeOf(42));
		expect(screen.getByTestId("workflow-detail-panel")).toHaveTextContent("It has not reviewed anything yet");
		expect(screen.queryByTestId("reviewer-rounds")).toBeNull();
		expect(screen.queryByTestId("reviewer-rules")).toBeNull();
		expect(screen.getByTestId("rules-intro")).toHaveTextContent("It will check them one by one when the worker opens its PR.");
		expect(screen.getByTestId("reviewer-next")).toHaveTextContent("as soon as the worker opens it");
	});

	it("keys the next sentence on the derived status, not the timing state", () => {
		const node = nodeOf(41);
		const reviewer = node.reviewer as NonNullable<Node["reviewer"]>;
		show({ ...node, reviewer: { ...reviewer, state: "waiting_pr", status: "scheduled" } });
		expect(screen.getByTestId("reviewer-next")).toHaveTextContent("The review is scheduled");
		expect(screen.getByTestId("reviewer-next")).not.toHaveTextContent("as soon as the worker opens it");
	});

	it("says a retrying reviewer is trying again", () => {
		const node = nodeOf(41);
		const reviewer = node.reviewer as NonNullable<Node["reviewer"]>;
		show({ ...node, reviewer: { ...reviewer, state: "waiting_pr", status: "retrying" } });
		expect(screen.getByTestId("reviewer-next")).toHaveTextContent("trying again on its own");
	});

	it("explains a review that predates the project rules without calling it a failure", () => {
		const node = nodeOf(41);
		show({ ...node, reviewer: { ...(node.reviewer as NonNullable<Node["reviewer"]>), ruleChecksAvailable: false } });
		expect(screen.getByTestId("rules-intro")).toHaveTextContent("predates project rules");
		expect(screen.queryByTestId("reviewer-rules")).toBeNull();
		expect(screen.queryByText("Not met")).toBeNull();
	});

	it("reads any verdict the daemon does not know as «No verdict»", () => {
		const node = nodeOf(41);
		const reviewer = node.reviewer as NonNullable<Node["reviewer"]>;
		show({ ...node, reviewer: { ...reviewer, state: "waiting_pr", rounds: [{ ...(reviewer.rounds[0] as (typeof reviewer.rounds)[number]), verdict: "" }] } });
		expect(screen.getByTestId("reviewer-rounds")).toHaveTextContent("No verdict");
	});

	it("selects the worker from the chip in the header", async () => {
		const onSelect = show(nodeOf(43));
		await userEvent.click(screen.getByRole("button", { name: /Open #43/ }));
		expect(onSelect).toHaveBeenCalledWith({ nodeId: "worker:node-43" });
	});

	it("shows the sub-issue's criteria the reviewer judges, with their state in words", () => {
		show(nodeOf(43));
		const criteria = within(screen.getByTestId("reviewer-criteria")).getAllByRole("listitem");
		expect(criteria).toHaveLength(3);
		expect(criteria[1]).toHaveAttribute("data-state", "no");
	});

	it("says what happened when the reviewer failed, instead of promising a next step", () => {
		show(nodeOf(45));
		const panel = screen.getByTestId("workflow-detail-panel");
		expect(within(panel).getByText("What happened")).toBeInTheDocument();
		expect(screen.getByTestId("reviewer-failure")).toHaveTextContent("9 attempts without a verdict. Last reason: it finished without recording its verdict.");
		expect(panel).toHaveTextContent("9 failed attempts (the last one 12m ago)");
		expect(panel).not.toHaveTextContent("It has not reviewed anything yet");
		expect(screen.getByTestId("rules-intro")).toHaveTextContent("It did not record a verdict, so no rule was checked.");
		expect(screen.queryByTestId("reviewer-next")).toBeNull();
		expect(within(panel).queryByText("What happens next")).toBeNull();
	});

	it("keeps the next step while the reviewer retries on its own", () => {
		const node = nodeOf(45);
		show({ ...node, reviewer: node.reviewer && { ...node.reviewer, status: "retrying", failedAttempts: 1 } });
		expect(screen.getByTestId("reviewer-failure")).toHaveTextContent("1 attempt without a verdict.");
		expect(screen.getByTestId("reviewer-next")).toBeInTheDocument();
	});

	it("shows no failure block for a reviewer with a verdict and no failed attempt", () => {
		show(nodeOf(41));
		expect(screen.queryByTestId("reviewer-failure")).toBeNull();
		expect(screen.getByTestId("reviewer-next")).toBeInTheDocument();
	});

	it("says how many commands a failed pass was denied and which kinds, without calling the list complete", () => {
		show(nodeOf(45));
		const denials = screen.getByTestId("reviewer-denials");
		expect(denials).toHaveTextContent("14 commands were blocked.");
		expect(denials).toHaveTextContent("Kinds recorded: git diff, git log, git show, gh pr view, gh pr diff, gh pr checks, delegient review, WebFetch, rg, cat, sed, other commands.");
		expect(denials).not.toHaveClass("line-clamp-4");
	});

	it("says one command was blocked, and shows nothing for a failed pass without denials", () => {
		const node = nodeOf(45);
		const reviewer = node.reviewer as NonNullable<Node["reviewer"]>;
		const lastFailure = reviewer.lastFailure as NonNullable<typeof reviewer.lastFailure>;
		show({ ...node, reviewer: { ...reviewer, lastFailure: { ...lastFailure, deniedCommandCount: 1, deniedCommands: ["git diff"] } } });
		expect(screen.getByTestId("reviewer-denials")).toHaveTextContent("1 command was blocked.Kinds recorded: git diff.");
		cleanup();
		show({ ...node, reviewer: { ...reviewer, lastFailure: { reason: lastFailure.reason, at: lastFailure.at } } });
		expect(screen.getByTestId("reviewer-failure")).toBeInTheDocument();
		expect(screen.queryByTestId("reviewer-denials")).toBeNull();
	});

	it("offers what to do only for a failed reviewer with a worker session", () => {
		show(nodeOf(45));
		expect(screen.getByText("What you can do")).toBeInTheDocument();
		expect(screen.getByTestId("failure-actions")).toHaveTextContent(nodeOf(45).workerSessionId as string);
	});

	it("offers nothing to do while the reviewer retries on its own or without a worker session", () => {
		const node = nodeOf(45);
		show({ ...node, reviewer: node.reviewer && { ...node.reviewer, status: "retrying" } });
		show({ ...node, workerSessionId: null });
		expect(screen.queryByTestId("failure-actions")).toBeNull();
		expect(screen.queryByText("What you can do")).toBeNull();
	});
});
