import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { workflowDemoPlan } from "../../../dev/workflow-demo-fixture";
import { TooltipProvider } from "../../ui/tooltip";

const { openExternal } = vi.hoisted(() => ({ openExternal: vi.fn().mockResolvedValue(undefined) }));
vi.mock("../../../lib/bridge", () => ({ aoBridge: { app: { openExternal } } }));

import { FinalPrPanel } from "./FinalPrPanel";

const midflight = workflowDemoPlan("midflight", "orch");
const done = workflowDemoPlan("done", "orch");
type Plan = typeof midflight;

function show(plan: Plan = midflight) {
	const onSelect = vi.fn();
	render(
		<QueryClientProvider client={new QueryClient()}>
			<TooltipProvider>
				<FinalPrPanel layout="beside" onClose={vi.fn()} onSelect={onSelect} plan={plan} />
			</TooltipProvider>
		</QueryClientProvider>,
	);
	return onSelect;
}

const conditions = () => within(screen.getByTestId("final-pr-conditions")).getAllByRole("listitem");

describe("FinalPrPanel", () => {
	it("shows where it goes, its state and when it was opened, with a link to GitHub (midflight)", () => {
		show();
		const panel = screen.getByTestId("workflow-detail-panel");
		expect(panel).toHaveTextContent("#55 · final PR of issue #40");
		expect(panel).toHaveTextContent("Final PR into main");
		expect(panel).toHaveTextContent("Draft");
		expect(panel).toHaveTextContent("feat/40-login-social→main");
		expect(panel).toHaveTextContent(/Opened · /);
		expect(within(panel).getAllByRole("button", { name: /Open on GitHub/ }).length).toBeGreaterThan(0);
	});

	it("answers «not yet» with the count of sub-issues still to integrate (1 of 4 in)", () => {
		show();
		expect(screen.getByTestId("final-pr-gate")).toHaveTextContent("Not yet");
		expect(screen.getByTestId("final-pr-sentence")).toHaveTextContent("3 sub-issues are still to integrate into the issue branch");
		const rows = conditions();
		expect(rows).toHaveLength(5);
		expect(rows[0]).toHaveAttribute("data-state", "wait");
		expect(rows[0]).toHaveTextContent("Sub-issues integrated · 1 of 4");
		expect(rows[1]).toHaveAttribute("data-state", "ok");
		expect(rows[1]).toHaveTextContent("4 of 4 green");
		expect(rows[2]).toHaveAttribute("data-state", "ok");
		expect(rows[3]).toHaveAttribute("data-state", "wait");
		expect(rows[3]).toHaveTextContent("main has 3 new commits");
		expect(rows[4]).toHaveAttribute("data-state", "wait");
		expect(rows[4]).toHaveTextContent("when it moves to ready");
	});

	it("never draws «up to date» green when the daemon does not say how far the issue branch is from main", () => {
		show({ ...midflight, issue: { ...midflight.issue, sync: undefined } });
		const row = conditions()[3] as HTMLElement;
		expect(row).toHaveAttribute("data-state", "wait");
		expect(row).toHaveTextContent("Delegient does not know yet whether main has changed.");
	});

	it("draws «up to date» green only when the issue branch is not behind", () => {
		show({ ...midflight, issue: { ...midflight.issue, sync: { behindDefault: 0, lastSyncedAt: null } } });
		expect(conditions()[3]).toHaveAttribute("data-state", "ok");
	});

	it("shows a failing CI as not met, and conflicts as not met", () => {
		const pr = midflight.finalPr as NonNullable<Plan["finalPr"]>;
		show({ ...midflight, finalPr: { ...pr, ci: "failing", mergeability: "conflicting" } });
		expect(conditions()[1]).toHaveAttribute("data-state", "no");
		expect(conditions()[2]).toHaveAttribute("data-state", "no");
	});

	it("says what the CI ran with everything together, one check per row", async () => {
		show();
		await userEvent.click(screen.getByRole("button", { name: /What tests run with everything together/ }));
		expect(screen.getByText(/The same as on each sub-PR/)).toBeInTheDocument();
		expect(screen.getByText("backend-tests")).toBeInTheDocument();
		expect(screen.getByText("lint")).toBeInTheDocument();
	});

	it("lists what is missing with a row per sub-issue that opens its worker", async () => {
		const onSelect = show();
		const missing = screen.getByTestId("final-pr-missing");
		expect(missing).toHaveTextContent("What is missing to integrate into main");
		expect(missing).toHaveTextContent("1 of 4 sub-issues ready");
		expect(missing).toHaveTextContent("Integrated into the issue branch · PR #56");
		expect(missing).toHaveTextContent("No PR yet");
		expect(missing).toHaveTextContent("The orchestrator never integrates into main".replace("The", "the"));
		await userEvent.click(within(missing).getByRole("button", { name: /^Open #43/ }));
		expect(onSelect).toHaveBeenCalledWith({ nodeId: "worker:node-43" });
	});

	it("shows the accumulated changes as numbers, and says so when the daemon gives none", () => {
		show();
		const changes = screen.getByTestId("final-pr-changes");
		expect(changes).toHaveTextContent("3");
		expect(changes).toHaveTextContent("+312");
		expect(changes).toHaveTextContent("−9");
		expect(changes).toHaveTextContent("Only what is already integrated");
	});

	it("says the accumulated changes are not computed when the final PR has none", () => {
		const pr = midflight.finalPr as NonNullable<Plan["finalPr"]>;
		show({ ...midflight, finalPr: { ...pr, changes: undefined } });
		expect(screen.getByTestId("final-pr-changes")).toHaveTextContent("Delegient does not compute the final PR's accumulated changes yet.");
	});

	it("references the issue and every sub-issue, and opens them on GitHub", async () => {
		show();
		const refs = within(screen.getByTestId("final-pr-refs"));
		expect(refs.getAllByRole("button").map((button) => button.textContent)).toEqual(["#40", "#41", "#42", "#43", "#44"]);
		await userEvent.click(refs.getByRole("button", { name: /#41/ }));
		expect(openExternal).toHaveBeenCalledWith("https://github.com/acme/app/issues/41");
	});

	it("writes the four steps with the default branch's name", () => {
		show({ ...midflight, defaultBranch: "develop" });
		const steps = within(screen.getByTestId("final-pr-steps")).getAllByRole("listitem");
		expect(steps).toHaveLength(4);
		expect(steps[0]).toHaveTextContent("brings the latest develop into the issue branch (merge, never rebase)");
		expect(steps[3]).toHaveTextContent("never integrates into develop");
		expect(screen.getByTestId("workflow-detail-panel")).toHaveTextContent("Final PR into develop");
	});

	it("answers «yes» and drops «what is missing» once everything is integrated and merged (done)", () => {
		show(done);
		expect(screen.getByTestId("final-pr-gate")).toHaveTextContent("Yes");
		expect(screen.getByTestId("final-pr-sentence")).toHaveTextContent("It was integrated into main.");
		expect(screen.getByTestId("workflow-detail-panel")).toHaveTextContent("Merged");
		expect(screen.queryByTestId("final-pr-missing")).toBeNull();
		expect(conditions().every((row) => row.getAttribute("data-state") === "ok")).toBe(true);
	});

	it("says it is ready for the person's review when everything is in and the checks pass", () => {
		const pr = done.finalPr as NonNullable<Plan["finalPr"]>;
		show({ ...done, status: "ready", finalPr: { ...pr, state: "draft", reviewDecision: "", mergeability: "mergeable" } });
		expect(screen.getByTestId("final-pr-sentence")).toHaveTextContent("Everything is integrated and checks pass. Only your review is left.");
		expect(conditions()[4]).toHaveAttribute("data-state", "wait");
	});

	it("says it has not been opened yet when there is no final PR, and links nothing", () => {
		show({ ...midflight, finalPr: null });
		const panel = screen.getByTestId("workflow-detail-panel");
		expect(panel).toHaveTextContent("It has not been opened yet");
		expect(panel).toHaveTextContent("Not opened yet");
		expect(panel).toHaveTextContent("Final PR of issue #40");
		expect(conditions()[1]).toHaveAttribute("data-state", "wait");
		expect(screen.getByTestId("final-pr-changes")).toHaveTextContent("does not compute");
	});
});
