import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { workflowDemoPlan } from "../../../dev/workflow-demo-fixture";
import { TooltipProvider } from "../../ui/tooltip";
import { EndPanel } from "./EndPanel";

const midflight = workflowDemoPlan("midflight", "orch");
type Plan = typeof midflight;

function show(plan: Plan = midflight) {
	const onSelect = vi.fn();
	render(
		<TooltipProvider>
			<EndPanel layout="beside" onClose={vi.fn()} onSelect={onSelect} plan={plan} />
		</TooltipProvider>,
	);
	return onSelect;
}

describe("EndPanel", () => {
	it("says it is the person who integrates, while the final PR is not ready", () => {
		show();
		const panel = screen.getByTestId("workflow-detail-panel");
		expect(panel).toHaveTextContent("End of the flow");
		expect(panel).toHaveTextContent("Integrated into main");
		expect(panel).toHaveTextContent("Merged into main · pending");
		expect(panel).toHaveTextContent("You integrate it when the final PR is ready.");
		expect(screen.getByTestId("end-final-pr")).toHaveTextContent("What is left is in final PR #55.");
	});

	it("selects the final PR from the link", async () => {
		const onSelect = show();
		await userEvent.click(within(screen.getByTestId("end-final-pr")).getByRole("button", { name: "final PR #55" }));
		expect(onSelect).toHaveBeenCalledWith({ nodeId: "final" });
	});

	it("says what happens on integration, without claiming GitHub closes anything", () => {
		show();
		const rows = within(screen.getByTestId("end-happens")).getAllByRole("listitem");
		expect(rows).toHaveLength(2);
		expect(rows[0]).toHaveTextContent("The final PR references #40, #41, #42, #43, and #44");
		expect(rows[1]).toHaveTextContent("This dot turns purple and the issue is finished");
		expect(rows.every((row) => row.getAttribute("data-state") === "wait")).toBe(true);
		expect(screen.getByTestId("end-panel")).not.toHaveTextContent(/closes/i);
	});

	it("shows the time it was integrated and every row as done once the plan is integrated", () => {
		show(workflowDemoPlan("done", "orch"));
		const panel = screen.getByTestId("workflow-detail-panel");
		expect(panel).toHaveTextContent("Merged into main");
		expect(panel).toHaveTextContent(/Integrated .+\./);
		expect(panel).not.toHaveTextContent("You integrate it");
		expect(screen.getByTestId("end-final-pr")).toHaveTextContent("Everything went through final PR #55.");
		expect(within(screen.getByTestId("end-happens")).getAllByRole("listitem").every((row) => row.getAttribute("data-state") === "ok")).toBe(true);
	});

	it("points at the final PR without a number while it is not open", () => {
		show({ ...midflight, finalPr: null });
		expect(screen.getByTestId("end-final-pr")).toHaveTextContent("What is left is in the final PR, which is not open yet.");
	});
});
