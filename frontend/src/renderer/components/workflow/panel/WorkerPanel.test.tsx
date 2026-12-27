import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { workflowDemoPlan } from "../../../dev/workflow-demo-fixture";
import { TooltipProvider } from "../../ui/tooltip";

vi.mock("../../../hooks/useWorkflowAgentDefaults", () => ({ useWorkflowAgentDefaults: () => ({}) }));
vi.mock("../../../lib/workflow-panel-queries", () => ({
	fetchFirstRequest: vi.fn().mockResolvedValue(null),
	fetchWorkerPrs: vi.fn().mockResolvedValue([]),
	fetchWorkerChanges: vi.fn().mockResolvedValue({ data: null, demo: false }),
	fetchWorkerPrFiles: vi.fn().mockResolvedValue({ files: [], truncated: false }),
	fetchDeliveredPrompts: vi.fn().mockResolvedValue([{ createdAt: "2026-12-09T12:00:00Z", id: 1, origin: "orchestrator", role: "task", text: "The brief" }]),
	fetchToolCalls: vi.fn().mockResolvedValue([]),
	fetchSessionServers: vi.fn().mockResolvedValue([]),
	fetchSessionMcpUsage: vi.fn().mockResolvedValue([]),
	fetchSessionEvents: vi.fn().mockResolvedValue({ currentFile: null, events: [], serverNow: "2026-12-09T12:00:00Z" }),
	fetchWorkflowSegments: vi.fn().mockResolvedValue([]),
	fetchWorkflowNodeTime: vi.fn().mockResolvedValue({ perNode: null, segments: [], serverNow: "2026-12-09T12:00:00Z" }),
	TOOL_CALLS_PAGE: 50,
	SESSION_EVENTS_LIMIT: 500,
	workflowPanelKeys: { prompts: (id: string) => ["pr", id], toolCalls: (id: string, k: string) => ["tc", id, k], servers: (id: string) => ["sv", id], mcpUsage: (id: string) => ["mu", id], events: (id: string) => ["ev", id], time: (id: string) => ["tm", id], nodeTime: (id: string, n: string) => ["nt", id, n], firstRequest: (id: string) => ["fr", id], scm: (id: string) => ["scm", id], changes: (id: string) => ["ch", id], prFiles: (id: string, n: number) => ["pf", id, n] },
}));

vi.mock("./WorkerChangesTab", () => ({ WorkerChangesTab: ({ onOpenFile }: { onOpenFile?: (path: string) => void }) => <button onClick={() => onOpenFile?.("a.go")} type="button">open a.go</button> }));
vi.mock("../../charts/LazyCharts", () => ({ LazyStackedBarChart: () => null, LazyTimelineChart: () => null }));

import { WorkerPanel } from "./WorkerPanel";

const plan = workflowDemoPlan("midflight", "orch");
const nodeOf = (number: number) => plan.nodes.find((n) => n.subIssue.number === number) as (typeof plan.nodes)[number];

function wrap(children: ReactNode) {
	return (
		<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
			<TooltipProvider>{children}</TooltipProvider>
		</QueryClientProvider>
	);
}

const props = () => ({ plan, layout: "beside" as const, onClose: vi.fn(), onSelect: vi.fn() });

beforeEach(() => vi.clearAllMocks());

describe("WorkerPanel", () => {
	it("shows the number, title, state, worker and reviewer lines", () => {
		render(wrap(<WorkerPanel {...props()} node={nodeOf(43)} />));
		expect(screen.getByText("#43 · Worker")).toBeInTheDocument();
		expect(screen.getByRole("heading", { level: 2, name: "Guardar sesión y refrescar token" })).toBeInTheDocument();
		expect(screen.getByText("Addressing comments")).toBeInTheDocument();
		const header = screen.getByRole("banner");
		expect(header).toHaveTextContent("Worker · Claude Code · medium reasoning");
		expect(header).toHaveTextContent("Reviewer · Codex · Requested changes");
	});

	it("leaves the reviewer line out for a node without a reviewer", () => {
		render(wrap(<WorkerPanel {...props()} node={nodeOf(44)} />));
		expect(screen.getByRole("banner")).not.toHaveTextContent("Reviewer");
	});

	it("starts on Summary and closes", async () => {
		const p = props();
		render(wrap(<WorkerPanel {...p} node={nodeOf(41)} />));
		expect(screen.getByRole("radio", { name: "Summary" })).toHaveAttribute("aria-checked", "true");
		await userEvent.setup().click(screen.getByRole("button", { name: "Close details" }));
		expect(p.onClose).toHaveBeenCalled();
	});

	it("hands the Changes tab the centre file opener", async () => {
		const user = userEvent.setup();
		const onOpenFile = vi.fn();
		render(wrap(<WorkerPanel {...props()} node={nodeOf(43)} onOpenFile={onOpenFile} />));
		await user.click(screen.getByRole("radio", { name: "Changes" }));
		await user.click(screen.getByRole("button", { name: "open a.go" }));
		expect(onOpenFile).toHaveBeenCalledWith("a.go");
	});

	it("opens Time and Usage in their own tabs instead of a placeholder", async () => {
		const user = userEvent.setup();
		render(wrap(<WorkerPanel {...props()} node={nodeOf(43)} />));
		await user.click(screen.getByRole("radio", { name: "Time" }));
		expect(await screen.findByTestId("worker-time")).toBeInTheDocument();
		await user.click(screen.getByRole("radio", { name: "Usage" }));
		expect(await screen.findByTestId("worker-usage")).toBeInTheDocument();
	});

	it("opens Instructions, Activity and History in their own tabs", async () => {
		const user = userEvent.setup();
		const p = props();
		render(wrap(<WorkerPanel {...p} node={nodeOf(43)} />));
		await user.click(screen.getByRole("radio", { name: "Instructions" }));
		expect(await screen.findByTestId("worker-instructions")).toBeInTheDocument();
		await user.click(screen.getByRole("radio", { name: "Activity" }));
		expect(await screen.findByTestId("worker-activity")).toBeInTheDocument();
		await user.click(screen.getByRole("radio", { name: "History" }));
		expect(await screen.findByTestId("worker-history")).toBeInTheDocument();
	});

	it("keeps the open tab when the plan refetches the same node", async () => {
		const user = userEvent.setup();
		const p = props();
		const { rerender } = render(wrap(<WorkerPanel {...p} node={nodeOf(41)} />));
		await user.click(screen.getByRole("radio", { name: "Git" }));
		rerender(wrap(<WorkerPanel {...p} node={{ ...nodeOf(41) }} plan={{ ...plan }} />));
		expect(screen.getByRole("radio", { name: "Git" })).toHaveAttribute("aria-checked", "true");
		await act(async () => undefined);
	});

	it("uses no entrance animation", () => {
		const { container } = render(wrap(<WorkerPanel {...props()} node={nodeOf(41)} />));
		expect(container.innerHTML).not.toMatch(/animate-|fade-in|slide-in/);
	});
});
