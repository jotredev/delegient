import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { workflowDemoPlan } from "../../../dev/workflow-demo-fixture";
import { TooltipProvider } from "../../ui/tooltip";

const motionState = vi.hoisted(() => ({ reduce: false, animate: vi.fn() }));

vi.mock("motion/react", async (importOriginal) => ({ ...(await importOriginal<typeof import("motion/react")>()), useReducedMotion: () => motionState.reduce }));
vi.mock("motion", async (importOriginal) => {
	const actual = await importOriginal<typeof import("motion")>();
	return {
		...actual,
		animate: (...args: unknown[]) => {
			motionState.animate(...args);
			return (actual.animate as (...a: unknown[]) => unknown)(...args);
		},
	};
});
vi.mock("../../../hooks/useWorkflowAgentDefaults", () => ({ useWorkflowAgentDefaults: () => ({}) }));
vi.mock("../../../lib/workflow-panel-queries", () => ({
	fetchFirstRequest: vi.fn().mockResolvedValue(null),
	fetchWorkerPrs: vi.fn().mockResolvedValue([]),
	fetchWorkerChanges: vi.fn().mockResolvedValue({ data: null, demo: false }),
	fetchWorkerFileDiff: vi.fn().mockResolvedValue({ patch: "", deferred: null, error: null }),
	workflowPanelKeys: { firstRequest: (id: string) => ["fr", id], scm: (id: string) => ["scm", id], changes: (id: string) => ["ch", id], fileDiff: (id: string, _s: unknown, path: string) => ["fd", id, path] },
}));

import { WorkflowDetailPanel } from "../WorkflowDetailPanel";
import { PanelSlot } from "./PanelSlot";

const plan = workflowDemoPlan("midflight", "orch");
const workers = plan.nodes.filter((node) => node.subIssue.number > 0);
const first = `worker:${workers[0]?.id}`;
const second = `worker:${workers[1]?.id}`;

function Wrapper({ nodeId, open = true }: { nodeId: string; open?: boolean }) {
	return (
		<QueryClientProvider client={new QueryClient()}>
			<TooltipProvider>
				<PanelSlot layout="beside" nodeId={nodeId} open={open} size={{ width: 480 }}>
					<WorkflowDetailPanel onClose={vi.fn()} onSelect={vi.fn()} plan={plan} selection={{ nodeId }} />
				</PanelSlot>
			</TooltipProvider>
		</QueryClientProvider>
	);
}

const entrances = () => motionState.animate.mock.calls.filter(([, keyframes]) => keyframes && "opacity" in (keyframes as object) && "y" in (keyframes as object));

beforeEach(() => {
	motionState.reduce = false;
	motionState.animate.mockClear();
});

describe("workflow panel motion", () => {
	it("staggers the content once on open, with the mockup's values", () => {
		render(<Wrapper nodeId={first} />);
		expect(entrances()).toHaveLength(1);
		const [targets, keyframes, options] = entrances()[0] as [HTMLElement[], { opacity: number[]; y: number[] }, { duration: number }];
		expect(targets.length).toBeGreaterThanOrEqual(3);
		expect(keyframes).toEqual({ opacity: [0, 1], y: [8, 0] });
		expect(options.duration).toBe(0.28);
	});

	it("does not replay the content when the tab changes", () => {
		render(<Wrapper nodeId={first} />);
		motionState.animate.mockClear();
		fireEvent.click(screen.getByRole("radio", { name: "Changes" }));
		fireEvent.click(screen.getByRole("radio", { name: "Summary" }));
		expect(entrances()).toHaveLength(0);
	});

	it("replays the content for another node", () => {
		const { rerender } = render(<Wrapper nodeId={first} />);
		motionState.animate.mockClear();
		rerender(<Wrapper nodeId={second} />);
		expect(entrances()).toHaveLength(1);
	});

	it("does nothing under reduced motion and unmounts at once", () => {
		motionState.reduce = true;
		const { rerender } = render(<Wrapper nodeId={first} />);
		expect(screen.getByTestId("workflow-detail-panel")).toBeInTheDocument();
		expect(entrances()).toHaveLength(0);
		rerender(<Wrapper nodeId={first} open={false} />);
		expect(screen.queryByTestId("workflow-detail-panel")).toBeNull();
	});

	it("unmounts the panel once its exit ends", async () => {
		const { rerender } = render(<Wrapper nodeId={first} />);
		rerender(<Wrapper nodeId={first} open={false} />);
		await act(async () => {});
		await waitFor(() => expect(screen.queryByTestId("workflow-detail-panel")).toBeNull());
	});
});
