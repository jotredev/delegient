import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { workflowDemoPlan } from "../../../dev/workflow-demo-fixture";
import { TooltipProvider } from "../../ui/tooltip";
import { SyncPanel } from "./SyncPanel";

const midflight = workflowDemoPlan("midflight", "orch");
type Plan = typeof midflight;

function show(plan: Plan = midflight) {
	render(
		<TooltipProvider>
			<SyncPanel layout="beside" onClose={vi.fn()} plan={plan} />
		</TooltipProvider>,
	);
}

describe("SyncPanel", () => {
	it("explains what it is, when it happens and how it is done, with the default branch's name", () => {
		show({ ...midflight, defaultBranch: "develop" });
		const panel = screen.getByTestId("sync-panel");
		expect(panel).toHaveTextContent("What it is");
		expect(panel).toHaveTextContent("Bringing the latest develop into the issue branch before the final PR is marked ready.");
		expect(panel).toHaveTextContent("If develop has not changed, it is not needed.");
		expect(panel).toHaveTextContent("With a merge, never a rebase, through the daemon.");
		expect(screen.getByTestId("workflow-detail-panel")).toHaveTextContent("Sync with main");
	});

	it("says «Not needed yet» while the plan is not syncing", () => {
		show();
		expect(screen.getByTestId("workflow-detail-panel")).toHaveTextContent("Not needed yet");
	});

	it("says «Syncing» while the plan syncs", () => {
		show({ ...midflight, status: "syncing" });
		expect(screen.getByTestId("workflow-detail-panel")).toHaveTextContent("Syncing");
		expect(screen.getByTestId("workflow-detail-panel")).not.toHaveTextContent("Not needed yet");
	});

	it("shows how far main is from the issue branch when the daemon says so, and that it was never synced", () => {
		show();
		expect(screen.getByTestId("sync-behind")).toHaveTextContent("main has 3 new commits");
		expect(screen.getByTestId("sync-last")).toHaveTextContent("The issue branch has not been synced yet.");
	});

	it("shows the time of the last sync, and «up to date» when main has not moved", () => {
		show(workflowDemoPlan("done", "orch"));
		expect(screen.getByTestId("sync-behind")).toHaveTextContent("Up to date with main");
		expect(screen.getByTestId("sync-last")).toHaveTextContent(/Last sync · /);
	});

	it("never claims main has not changed when the daemon does not say", () => {
		show({ ...midflight, issue: { ...midflight.issue, sync: undefined } });
		expect(screen.getByTestId("sync-behind")).toHaveTextContent("Delegient does not know yet whether main has changed.");
		expect(screen.getByTestId("sync-now")).not.toHaveTextContent("Up to date");
	});

	it("takes the state of a real sync node", () => {
		const node = { ...(midflight.nodes[0] as Plan["nodes"][number]), id: "node-sync", kind: "sync" as const, state: "working" as const };
		show({ ...midflight, nodes: [...midflight.nodes, node] });
		expect(screen.getByTestId("workflow-detail-panel")).toHaveTextContent("Working");
	});
});
