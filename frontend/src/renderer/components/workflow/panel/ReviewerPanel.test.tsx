import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { workflowDemoPlan } from "../../../dev/workflow-demo-fixture";
import { TooltipProvider } from "../../ui/tooltip";

vi.mock("../../../hooks/useWorkflowAgentDefaults", () => ({ useWorkflowAgentDefaults: () => ({}) }));
vi.mock("./ReviewerFailureActions", () => ({
	ReviewerFailureActions: (props: { workerSessionId: string; prUrl?: string }) => <div data-pr-url={props.prUrl} data-testid="failure-actions">{props.workerSessionId}</div>,
}));

import { ReviewerPanel } from "./ReviewerPanel";

const demo = workflowDemoPlan("midflight", "orch", { failedReviewer: true });
const laneOf = (number: number) => demo.nodes.find((n) => n.subIssue.number === number)!.reviewer!;
type Review = NonNullable<typeof demo.finalReview>;

/** The panel of the one reviewer card, with `review` as the final PR's review. */
function show(review: Partial<Review>, onSelect = vi.fn(), over: Partial<typeof demo> = {}) {
	const plan = { ...demo, finalReview: { ...demo.finalReview!, ...review }, ...over };
	render(
		<QueryClientProvider client={new QueryClient()}>
			<TooltipProvider>
				<ReviewerPanel layout="beside" onClose={vi.fn()} onSelect={onSelect} plan={plan} />
			</TooltipProvider>
		</QueryClientProvider>,
	);
	return onSelect;
}

const rule = (text: string) => screen.getByText(text).closest("li") as HTMLElement;
const next = () => screen.getByTestId("reviewer-next");

describe("ReviewerPanel", () => {
	it("says nobody asked for the review yet and lists no rules", () => {
		// What the daemon sends for a plan with no run at all.
		show({ ruleChecksAvailable: false, rounds: [] });
		const panel = screen.getByTestId("workflow-detail-panel");
		expect(panel).toHaveTextContent("Review of the final PR for #40");
		expect(panel).toHaveTextContent("Not requested");
		expect(panel).toHaveTextContent("No verdict has been recorded yet.");
		expect(screen.queryByTestId("reviewer-rounds")).toBeNull();
		expect(screen.queryByTestId("reviewer-rules")).toBeNull();
		expect(screen.getByTestId("rules-intro")).toHaveTextContent("when the final PR is reviewed");
		expect(next()).toHaveTextContent("once the final PR is open and ready");
	});

	it("shows an approved review: the agent, the round and every rule met", () => {
		show(laneOf(41));
		const panel = screen.getByTestId("workflow-detail-panel");
		expect(panel).toHaveTextContent("Reviewer · Codex");
		expect(panel).toHaveTextContent("gpt-5-codex");
		const rounds = within(screen.getByTestId("reviewer-rounds")).getAllByRole("listitem");
		expect(rounds).toHaveLength(1);
		expect(rounds[0]).toHaveTextContent("Round 1 · 9b21d4e");
		expect(rounds[0]).toHaveTextContent("Los endpoints cumplen el contrato");
		const rules = within(screen.getByTestId("reviewer-rules")).getAllByRole("listitem");
		expect(rules).toHaveLength(4);
		expect(rules.every((row) => row.getAttribute("data-state") === "ok")).toBe(true);
		expect(rules[0]).toHaveTextContent("AGENTS.md · line 12");
		expect(next()).toHaveTextContent("the final PR is yours to merge");
	});

	it("shows the round that asked for changes, one failing rule and what happens next", () => {
		show(laneOf(43));
		expect(screen.getByTestId("reviewer-rounds")).toHaveTextContent("Asked for changes");
		expect(screen.getByTestId("reviewer-rounds")).toHaveTextContent("llavero del sistema");
		expect(next()).toHaveTextContent("the worker of each part fixes them");
		const failed = rule("Ningún secreto se guarda en texto plano");
		expect(failed).toHaveAttribute("data-state", "no");
		expect(failed).toHaveTextContent("Not met");
	});

	it("explains a review that predates the project rules without calling it a failure", () => {
		show({ ...laneOf(41), ruleChecksAvailable: false });
		expect(screen.getByTestId("rules-intro")).toHaveTextContent("predates project rules");
		expect(screen.queryByTestId("reviewer-rules")).toBeNull();
	});

	it("reads any verdict the daemon does not know as «No verdict»", () => {
		const lane = laneOf(41);
		show({ ...lane, state: "waiting_pr", rounds: [{ ...lane.rounds[0]!, verdict: "" }] });
		expect(screen.getByTestId("reviewer-rounds")).toHaveTextContent("No verdict");
	});

	it("opens the final PR from the chip in the header", async () => {
		const onSelect = show({});
		await userEvent.click(screen.getByRole("button", { name: /Final PR/ }));
		expect(onSelect).toHaveBeenCalledWith({ nodeId: "final" });
	});

	it("says what happened when the reviewer failed, instead of promising a next step", () => {
		show(laneOf(45));
		const panel = screen.getByTestId("workflow-detail-panel");
		expect(within(panel).getByText("What happened")).toBeInTheDocument();
		expect(screen.getByTestId("reviewer-failure")).toHaveTextContent("9 attempts without a verdict. Last reason: it finished without recording its verdict.");
		expect(panel).toHaveTextContent("9 failed attempts (the last one 12m ago)");
		expect(screen.getByTestId("rules-intro")).toHaveTextContent("It did not record a verdict, so no rule was checked.");
		expect(screen.queryByTestId("reviewer-next")).toBeNull();
	});

	it("says how many commands a failed pass was denied and which kinds", () => {
		show(laneOf(45));
		const denials = screen.getByTestId("reviewer-denials");
		expect(denials).toHaveTextContent("14 commands were blocked.");
		expect(denials).toHaveTextContent("Kinds recorded: git diff, git log, git show, gh pr view, gh pr diff, gh pr checks, delegient review, WebFetch, rg, cat, sed, other commands.");
		cleanup();
		const lastFailure = laneOf(45).lastFailure!;
		show({ ...laneOf(45), lastFailure: { reason: lastFailure.reason, at: lastFailure.at } });
		expect(screen.getByTestId("reviewer-failure")).toBeInTheDocument();
		expect(screen.queryByTestId("reviewer-denials")).toBeNull();
	});

	it("retries a failed final review through the orchestrator's session", () => {
		show(laneOf(45));
		expect(screen.getByTestId("failure-actions")).toHaveTextContent("orch");
		expect(screen.getByTestId("failure-actions")).toHaveAttribute("data-pr-url", demo.finalPr!.url);
	});

	it.each([
		["merged", 41, "already merged"],
		["merged", 43, "already merged"],
		["merged", 45, "already merged"],
		["closed", 43, "closed without merging"],
		["closed", 45, "closed without merging"],
	] as const)("promises and offers nothing once the final PR is %s (#%i's review)", (state, number, text) => {
		show(laneOf(number), vi.fn(), { finalPr: { ...demo.finalPr!, state } });
		// A failed pass on a closed PR is simply no review.
		expect(next()).toHaveTextContent(number === 45 ? "The PR was not reviewed" : text);
		expect(screen.queryByTestId("failure-actions")).toBeNull();
		expect(screen.queryByText("What you can do")).toBeNull();
		// The verdicts stay; rules nobody will check are not listed as pending.
		if (laneOf(number).rounds.length > 0) expect(screen.getByTestId("reviewer-rounds")).toBeInTheDocument();
		else expect(screen.queryByTestId("rules-intro")).toBeNull();
	});

	it("offers nothing to do while the reviewer retries on its own", () => {
		show({ ...laneOf(45), status: "retrying", failedAttempts: 1 });
		expect(screen.getByTestId("reviewer-failure")).toHaveTextContent("1 attempt without a verdict.");
		expect(next()).toHaveTextContent("trying again on its own");
		expect(screen.queryByTestId("failure-actions")).toBeNull();
	});
});
