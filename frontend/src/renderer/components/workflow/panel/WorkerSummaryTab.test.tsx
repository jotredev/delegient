import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { workflowDemoPlan } from "../../../dev/workflow-demo-fixture";
import { demoFirstRequest, demoWorkerPrs } from "../../../dev/workflow-demo-panels";
import { TooltipProvider } from "../../ui/tooltip";

const { first, prs, openExternal } = vi.hoisted(() => ({ first: vi.fn(), prs: vi.fn(), openExternal: vi.fn() }));
vi.mock("../../../lib/workflow-panel-queries", () => ({
	fetchFirstRequest: first,
	fetchWorkerPrs: prs,
	workflowPanelKeys: { firstRequest: (id: string) => ["fr", id], scm: (id: string) => ["scm", id] },
}));
vi.mock("../../../lib/bridge", () => ({ aoBridge: { app: { openExternal } } }));
const workerQueue = vi.hoisted(() => ({ entries: [] as unknown[] }));
vi.mock("../../../hooks/useWorkerQueue", () => ({ useWorkerQueue: () => ({ data: { active: 5, limit: 5, entries: workerQueue.entries } }) }));

import { WorkerSummaryTab } from "./WorkerSummaryTab";

const plan = workflowDemoPlan("midflight", "orch");
const nodeOf = (number: number) => plan.nodes.find((n) => n.subIssue.number === number) as (typeof plan.nodes)[number];

function renderTab(number: number, overrides: Partial<(typeof plan.nodes)[number]> = {}, inPlan = plan) {
	const onSelect = vi.fn();
	const node = { ...nodeOf(number), ...overrides };
	render(
		<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
			<TooltipProvider>
				<WorkerSummaryTab node={node} onSelect={onSelect} plan={inPlan} />
			</TooltipProvider>
		</QueryClientProvider>,
	);
	return { onSelect, node };
}

beforeEach(() => {
	vi.clearAllMocks();
	first.mockImplementation(async (id: string) => demoFirstRequest("midflight", id, Date.now()));
	prs.mockImplementation(async (id: string) => demoWorkerPrs("midflight", id, Date.now()));
	openExternal.mockResolvedValue(undefined);
});

describe("WorkerSummaryTab gate", () => {
	it("answers yes with the integrated sentence for an integrated worker, with every condition met", async () => {
		renderTab(41);
		const gate = screen.getByTestId("workflow-gate");
		expect(within(gate).getByText("Can it be integrated into the issue branch?")).toBeInTheDocument();
		expect(within(gate).getByText("Integrated into the issue branch")).toBeInTheDocument();
		expect(within(gate).getByText("It passed the three conditions and the orchestrator integrated it.")).toBeInTheDocument();
		const rows = within(gate).getAllByRole("listitem");
		expect(rows.map((row) => row.getAttribute("data-state"))).toEqual(["ok", "ok", "ok"]);
		expect(await within(gate).findAllByText(/4 of 4 green/)).toHaveLength(2);
	});

	it("says what is missing while the reviewer has not approved (fixing)", () => {
		renderTab(43, { pr: { ...(nodeOf(43).pr as NonNullable<(typeof plan.nodes)[number]["pr"]>), integrable: { approved: false, checksRan: true, ci: true, noConflicts: true } } });
		const gate = screen.getByTestId("workflow-gate");
		expect(within(gate).getByText("Not yet")).toBeInTheDocument();
		expect(within(gate).getByText("Missing: reviewer approval.")).toBeInTheDocument();
		const states = within(gate).getAllByRole("listitem").map((row) => row.getAttribute("data-state"));
		expect(states).toEqual(["ok", "no", "ok"]);
		// Colour is never the only signal: every row carries its state in words for assistive tech.
		expect(within(gate).getByText(/Not met/)).toBeInTheDocument();
	});

	it("says there is no PR yet, evaluates nothing and shows when the CI starts (working, no PR)", () => {
		renderTab(42);
		const gate = screen.getByTestId("workflow-gate");
		expect(within(gate).getByText("There is no PR yet: it is evaluated when the worker opens it.")).toBeInTheDocument();
		expect(within(gate).getByText("They start when the worker opens its PR.")).toBeInTheDocument();
		expect(within(gate).queryAllByRole("listitem")).toHaveLength(0);
		expect(prs).not.toHaveBeenCalled();
	});

	it("lists what the CI ran, one check per row, once the disclosure is opened", async () => {
		const user = userEvent.setup();
		renderTab(41);
		const toggle = await screen.findByRole("button", { name: /What the CI checked/ });
		expect(toggle).toHaveAttribute("aria-expanded", "false");
		expect(screen.queryByText("backend-tests")).toBeNull();
		await user.click(toggle);
		expect(toggle).toHaveAttribute("aria-expanded", "true");
		expect(screen.getByText("backend-tests")).toBeInTheDocument();
		expect(screen.getAllByText("Passed")).toHaveLength(4);
		await user.click(screen.getByRole("button", { name: "Open on GitHub: backend-tests" }));
		expect(openExternal).toHaveBeenCalledWith(expect.stringContaining("/pull/56"));
	});
});

describe("WorkerSummaryTab content", () => {
	it("shows what the worker was asked and a link to the sub-issue", async () => {
		const user = userEvent.setup();
		renderTab(41, { brief: undefined });
		expect(await screen.findByText(/Crear los endpoints/)).toBeInTheDocument();
		expect(screen.getByText("What it was asked")).toBeInTheDocument();
		await user.click(screen.getByRole("button", { name: "Open the sub-issue on GitHub" }));
		expect(openExternal).toHaveBeenCalledWith("https://github.com/acme/app/issues/41");
	});

	it("is honest when the worker has no conversation yet (not started)", async () => {
		renderTab(44, { brief: undefined });
		expect(await screen.findByText(/does not store this sub-issue's description yet/)).toBeInTheDocument();
		expect(screen.getByText("What it will do")).toBeInTheDocument();
		expect(first).not.toHaveBeenCalled();
	});

	it("never invents the criteria: it says they live on GitHub", () => {
		renderTab(42, { brief: undefined });
		expect(screen.getByText("What it must meet")).toBeInTheDocument();
		expect(screen.getByText("This sub-issue's criteria live on GitHub; Delegient does not store them yet.")).toBeInTheDocument();
	});

	it("clamps a long request behind a Show all toggle", async () => {
		const user = userEvent.setup();
		first.mockResolvedValue({ text: "x".repeat(800), at: "t" });
		renderTab(42, { brief: undefined });
		const toggle = await screen.findByRole("button", { name: "Show all" });
		expect(screen.getByTestId("workflow-request").className).toContain("line-clamp-6");
		await user.click(toggle);
		expect(screen.getByTestId("workflow-request").className).not.toContain("line-clamp-6");
		expect(screen.getByRole("button", { name: "Show less" })).toHaveAttribute("aria-expanded", "true");
	});
});

describe("WorkerSummaryTab brief", () => {
	it("shows what it will do, the files it plans to touch and each criterion with its state in words", () => {
		renderTab(43);
		expect(screen.getByTestId("workflow-brief-body")).toHaveTextContent("Guardar la sesión del usuario de forma segura y renovar el token antes de que caduque, para que nadie tenga que volver a iniciar sesión cada hora.");
		expect(screen.getByText("backend/internal/auth/session_store.go")).toBeInTheDocument();
		const rows = within(screen.getByTestId("workflow-criteria")).getAllByRole("listitem");
		expect(rows.map((row) => row.getAttribute("data-state"))).toEqual(["ok", "no", "wait"]);
		expect(within(rows[1] as HTMLElement).getByText(/Not met/)).toBeInTheDocument();
		expect(within(rows[1] as HTMLElement).getByText("How it is checked: Regla del revisor: ningún secreto en texto plano")).toBeInTheDocument();
		expect(screen.queryByText(/criteria live on GitHub/)).toBeNull();
	});

	it("treats a criterion the orchestrator has not reported on as pending", () => {
		renderTab(42);
		const rows = within(screen.getByTestId("workflow-criteria")).getAllByRole("listitem");
		expect(rows.map((row) => row.getAttribute("data-state"))).toEqual(["wait", "wait", "wait"]);
	});
});

describe("WorkerSummaryTab order", () => {
	it("lists what it waited for and who it unblocks, and opens a worker on click", async () => {
		const user = userEvent.setup();
		const { onSelect } = renderTab(41);
		expect(screen.getByText("Unblocks")).toBeInTheDocument();
		await user.click(screen.getByRole("button", { name: /Open #43/ }));
		expect(onSelect).toHaveBeenCalledWith({ nodeId: "worker:node-43" });
		expect(screen.getByRole("button", { name: /Open #44/ })).toBeInTheDocument();
	});

	it("separates the dependency it waited for from the ones it still waits for", () => {
		renderTab(44);
		expect(screen.getByText("Waited for")).toBeInTheDocument();
		expect(screen.getByText("Waits for")).toBeInTheDocument();
		expect(screen.getByRole("button", { name: /Open #41/ })).toBeInTheDocument();
		expect(screen.getByRole("button", { name: /Open #42/ })).toBeInTheDocument();
	});

	it("says it depends on nobody and blocks nobody", () => {
		const alone = { ...nodeOf(42), dependsOn: [], dependencies: [] };
		renderTab(42, alone, { ...plan, nodes: [alone] });
		expect(screen.getByText("It depends on nobody and blocks nobody.")).toBeInTheDocument();
	});
});

describe("a worker waiting in the queue", () => {
	const created = workflowDemoPlan("created", "orch");
	const node41 = () => created.nodes.find((n) => n.subIssue.number === 41) as (typeof created.nodes)[number];
	beforeEach(() => { workerQueue.entries = []; });

	it("says why it waits, its place and what it starts with", () => {
		workerQueue.entries = [{ id: 7, projectId: "p", issueNumber: 41, reason: "capacity", waitingOn: [], position: 2, createdAt: "2026-12-14T09:00:00Z", active: 5, limit: 5, planned: { agent: "codex", model: "gpt-6", effort: "high" } }];
		render(
			<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
				<TooltipProvider><WorkerSummaryTab node={node41()} onSelect={vi.fn()} plan={created} /></TooltipProvider>
			</QueryClientProvider>,
		);
		const section = screen.getByRole("region", { name: "In the queue" });
		expect(section).toHaveTextContent("No free place (5 of 5)");
		expect(section).toHaveTextContent("Place 2 in the queue");
		expect(section).toHaveTextContent("Starts with Codex · gpt-6 · high");
	});

	it("shows no queue section for a worker that is not queued", () => {
		render(
			<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
				<TooltipProvider><WorkerSummaryTab node={node41()} onSelect={vi.fn()} plan={created} /></TooltipProvider>
			</QueryClientProvider>,
		);
		expect(screen.queryByRole("region", { name: "In the queue" })).not.toBeInTheDocument();
	});
});

describe("WorkerSummaryTab past reviews", () => {
	it("keeps the reviews a part had in a plan made before the single review, like #106's", () => {
		// Integrated part with its own two rounds, and nobody ever asked for the final review.
		const reviewer = { ...nodeOf(43).reviewer!, status: "approved" as const, state: "approved" as const, rounds: [...nodeOf(43).reviewer!.rounds, { ...nodeOf(41).reviewer!.rounds[0]!, round: 2, runId: "run-2" }] };
		renderTab(41, { reviewer });
		const reviews = screen.getByTestId("worker-reviews");
		expect(within(reviews).getByText("Reviews")).toBeInTheDocument();
		const rounds = within(reviews).getByTestId("reviewer-rounds").querySelectorAll(":scope > li");
		expect(rounds).toHaveLength(2);
		expect(rounds[0]).toHaveTextContent("Asked for changes");
		expect(rounds[1]).toHaveTextContent("Approved");
	});

	it("shows no review section for a part that never had one", () => {
		renderTab(42);
		expect(screen.queryByTestId("worker-reviews")).toBeNull();
	});

	it("does not ask a part that ended without a PR to meet the integration conditions", () => {
		renderTab(42, { state: "done", displayStatus: "Exited", reviewer: null });
		expect(screen.queryByTestId("workflow-gate")).toBeNull();
	});
});
