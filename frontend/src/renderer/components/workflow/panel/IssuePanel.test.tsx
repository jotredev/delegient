import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { workflowDemoPlan } from "../../../dev/workflow-demo-fixture";
import { demoDeliveredPrompts, demoFirstRequest, demoPlanTime, demoSessionView } from "../../../dev/workflow-demo-panels";
import { TooltipProvider } from "../../ui/tooltip";

const { prompts, first, session } = vi.hoisted(() => ({ prompts: vi.fn(), first: vi.fn(), session: vi.fn() }));
vi.mock("../../../hooks/useWorkflowAgentDefaults", () => ({ useWorkflowAgentDefaults: () => ({}) }));
vi.mock("../../../lib/workflow-panel-queries", () => ({
	fetchDeliveredPrompts: prompts,
	fetchFirstRequest: first,
	fetchSessionView: session,
	fetchWorkflowPlanTime: vi.fn(async () => demoPlanTime("midflight", Date.now())),
	workflowPanelKeys: { planTime: (id: string) => ["pt", id], prompts: (id: string) => ["pr", id], firstRequest: (id: string) => ["fr", id], sessionView: (id: string) => ["sv", id] },
}));

import { IssuePanel } from "./IssuePanel";

vi.mock("../../charts/LazyCharts", () => ({ LazyTimelineChart: () => null, LazyStackedBarChart: () => null }));

const basePlan = workflowDemoPlan("midflight", "orch");
type Plan = typeof basePlan;

function show(plan: Plan = basePlan, extra: { section?: "request"; onSelect?: () => void; onWidth?: () => void } = {}) {
	const props = { onClose: vi.fn(), onSelect: vi.fn(), onWidth: vi.fn(), ...extra };
	const view = render(
		<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
			<TooltipProvider>
				<IssuePanel layout="beside" plan={plan} {...props} />
			</TooltipProvider>
		</QueryClientProvider>,
	);
	return { ...view, ...props };
}

beforeEach(() => {
	vi.clearAllMocks();
	prompts.mockImplementation(async (id: string) => demoDeliveredPrompts("midflight", id, Date.now()));
	first.mockImplementation(async (id: string) => demoFirstRequest("midflight", id, Date.now()));
	session.mockImplementation(async (id: string) => demoSessionView("midflight", id));
});
afterEach(() => vi.useRealTimers());

describe("IssuePanel", () => {
	it("shows the issue, its state, the orchestrator's model and effort and the tally", async () => {
		show();
		const panel = screen.getByTestId("workflow-detail-panel");
		expect(panel).toHaveTextContent("#40 · Orchestrator");
		expect(panel).toHaveTextContent("Inicio de sesión con Google y GitHub");
		expect(panel).toHaveTextContent("In progress");
		expect(await screen.findByText("claude-opus-5-5")).toBeInTheDocument();
		expect(panel).toHaveTextContent("Orchestrator · Claude Code");
		expect(panel).toHaveTextContent("high reasoning");
		expect(screen.getByTestId("issue-tally")).toHaveTextContent("4 sub-issues · 1 integrated · 2 working · 1 waiting");
		expect(screen.getByTestId("issue-tally")).toHaveTextContent(/running for \d+h \d+m \d+s/);
	});

	it("has four tabs, each named, in a group named after the issue detail", () => {
		show();
		expect(screen.getByRole("group", { name: "Issue detail" })).toBeInTheDocument();
		for (const name of ["Summary", "Instructions", "Workers", "Time"]) expect(screen.getByRole("radio", { name })).toBeInTheDocument();
		expect(screen.getAllByRole("radio")).toHaveLength(4);
	});

	it("names an icon-only tab in a tooltip when it takes keyboard focus", async () => {
		const user = userEvent.setup();
		show();
		await user.tab();
		await user.tab();
		await user.keyboard("{ArrowRight}");
		expect(await screen.findByRole("tooltip")).toHaveTextContent("Instructions");
	});

	it("opens on Instrucciones and focuses «What you asked» for the section request", async () => {
		show(basePlan, { section: "request" });
		expect(screen.getByRole("radio", { name: "Instructions" })).toHaveAttribute("aria-checked", "true");
		const heading = await screen.findByTestId("issue-request-heading");
		expect(heading).toHaveFocus();
	});

	it("starts on Resumen when there is no section", () => {
		show();
		expect(screen.getByRole("radio", { name: "Summary" })).toHaveAttribute("aria-checked", "true");
		expect(screen.getByTestId("issue-summary")).toBeInTheDocument();
	});

	it("keeps the header without a model when the orchestrator session is not found", async () => {
		session.mockResolvedValue(null);
		show();
		await screen.findByTestId("issue-tally");
		expect(screen.getByTestId("workflow-detail-panel")).toHaveTextContent("Orchestrator");
		expect(screen.getByTestId("workflow-detail-panel")).not.toHaveTextContent("claude-opus-5-5");
	});

	it("asks for the wide panel only on Tiempo", async () => {
		const user = userEvent.setup();
		const { onWidth } = show();
		expect(onWidth).toHaveBeenLastCalledWith("default");
		await user.click(screen.getByRole("radio", { name: "Time" }));
		expect(onWidth).toHaveBeenLastCalledWith("wide");
	});
});

describe("IssuePanel clock", () => {
	const settle = () => act(async () => void (await Promise.resolve()));

	it("ticks every second while the plan runs", async () => {
		vi.useFakeTimers({ toFake: ["setInterval", "clearInterval", "Date"] });
		vi.setSystemTime(Date.parse(basePlan.serverNow));
		show();
		await settle();
		const clock = () => screen.getByTestId("issue-tally").querySelector("[data-live]") as HTMLElement;
		expect(clock().dataset.live).toBe("true");
		const before = clock().textContent;
		act(() => void vi.advanceTimersByTime(3000));
		expect(clock().textContent).not.toBe(before);
	});

	it("stands still once the plan is waiting for the person or over", async () => {
		vi.useFakeTimers({ toFake: ["setInterval", "clearInterval", "Date"] });
		vi.setSystemTime(Date.parse(basePlan.serverNow));
		show({ ...basePlan, status: "ready" });
		await settle();
		const clock = screen.getByTestId("issue-tally").querySelector("[data-live]") as HTMLElement;
		expect(clock.dataset.live).toBe("false");
		const before = clock.textContent;
		act(() => void vi.advanceTimersByTime(5000));
		expect(clock.textContent).toBe(before);
	});
});

describe("IssueSummaryTab (inside the panel)", () => {
	it("says where the plan stands and lists the sub-issues, each opening its worker", async () => {
		const user = userEvent.setup();
		const { onSelect } = show();
		expect(screen.getByTestId("issue-status-sentence")).toHaveTextContent("The workers are working on the sub-issues");
		expect(screen.getByTestId("issue-progress")).toHaveTextContent("1 of 4 sub-issues integrated");
		const rows = screen.getAllByRole("button", { name: /^Open #4\d/ });
		expect(rows).toHaveLength(4);
		await user.click(rows[2] as HTMLElement);
		expect(onSelect).toHaveBeenCalledWith({ nodeId: "worker:node-43" });
		expect(screen.getByTestId("issue-estimate")).toHaveTextContent("2h 50m");
	});

	it("never presents a partial estimate as the total", () => {
		const nodes = basePlan.nodes.map((node, index) => (index === 0 ? { ...node, estimateSeconds: null } : node));
		show({ ...basePlan, nodes });
		expect(screen.getByTestId("issue-estimate")).toHaveTextContent("Not estimated");
	});
});

describe("IssueInstructionsTab (inside the panel)", () => {
	async function openInstructions() {
		const user = userEvent.setup();
		const view = show();
		await user.click(screen.getByRole("radio", { name: "Instructions" }));
		await screen.findAllByTestId("issue-message");
		return { user, ...view };
	}

	it("shows what the person asked, the later message with its time, and the exact text", async () => {
		const { user } = await openInstructions();
		const messages = screen.getAllByTestId("issue-message");
		expect(messages).toHaveLength(2);
		expect(messages[0]).toHaveTextContent("You→ Orchestrator ·");
		expect(messages[0]).toHaveTextContent("Quiero que los usuarios puedan iniciar sesión");
		expect(messages[0]).not.toHaveTextContent("later message");
		expect(messages[1]).toHaveTextContent("later message");
		expect(messages[1]).toHaveTextContent("Los tests de extremo a extremo");
		await user.click(screen.getByRole("button", { name: /See the exact text it received/ }));
		const blocks = screen.getAllByTestId("issue-text-block");
		const exact = blocks[blocks.length - 1] as HTMLElement;
		expect(exact.textContent).toContain("You are the orchestrator of the project");
		expect(exact.textContent).toContain("Quiero que los usuarios");
		expect(exact.textContent?.indexOf("orchestrator of the project")).toBeLessThan(exact.textContent?.indexOf("Quiero que") ?? 0);
	});

	it("shows the standing rules Delegient added when the daemon stored them", async () => {
		await openInstructions();
		expect(screen.getByText(/This is the text it added, as stored/)).toBeInTheDocument();
	});

	it("says honestly that the added text is not stored when only the person's messages exist", async () => {
		prompts.mockResolvedValue([{ createdAt: "2026-12-10T09:00:00Z", id: 1, origin: "person", role: "task", text: "Haz el login" }]);
		await openInstructions();
		expect(screen.getByText(/Delegient does not store that text with the session yet/)).toBeInTheDocument();
		expect(screen.queryByTestId("issue-text-block")).toBeNull();
	});

	it("falls back to the first message of the history, and says so, when nothing was recorded", async () => {
		prompts.mockResolvedValue([]);
		await openInstructions();
		expect(screen.getByTestId("issue-instructions")).toHaveTextContent("Delegient did not store the exact text of this session");
		expect(screen.getAllByTestId("issue-message")).toHaveLength(1);
	});

	it("says it found nothing when there is no record at all", async () => {
		prompts.mockResolvedValue([]);
		first.mockResolvedValue(null);
		const user = userEvent.setup();
		show();
		await user.click(screen.getByRole("radio", { name: "Instructions" }));
		expect(await screen.findByText("What you asked was not found in this session's history.")).toBeInTheDocument();
	});
});
