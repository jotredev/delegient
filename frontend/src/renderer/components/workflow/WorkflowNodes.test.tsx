import { ReactFlowProvider, type NodeProps } from "@xyflow/react";
import { fireEvent, render, screen, within } from "@testing-library/react";
import type { ComponentType } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { workflowDemoPlan, type WorkflowPlan } from "../../dev/workflow-demo-fixture";
import { buildWorkflowGraph, mapId } from "../../lib/workflow-graph";
import { installReactFlowDomMocks } from "../../test/react-flow-test-utils";
import { TooltipProvider } from "../ui/tooltip";
import { EndNode } from "./EndNode";
import { FinalPrNode } from "./FinalPrNode";
import { IssueNode } from "./IssueNode";
import { ReviewerNode } from "./ReviewerNode";
import { SyncNode } from "./SyncNode";
import { WorkerNode } from "./WorkerNode";
import { WorkflowMapContext, type FlowNode, type WorkflowMapContextValue } from "./WorkflowMapContext";

const base: WorkflowMapContextValue = {
	selection: null,
	select: vi.fn(),
	hoveredId: null,
	setHoveredId: vi.fn(),
	related: null,
	focus: null,
	orientation: "horizontal",
	goToChat: vi.fn(),
	now: Date.now(),
	railX: 0,
	agentDefaults: {},
	orchestratorAgent: "",
	tabStopId: "",
	queue: [],
};

function renderNode(
	Component: ComponentType<NodeProps<FlowNode>>,
	plan: WorkflowPlan,
	id: string,
	context: Partial<WorkflowMapContextValue> = {},
) {
	const node = buildWorkflowGraph(plan, "horizontal").nodes.find((n) => n.id === id);
	if (!node) throw new Error(`no node ${id}`);
	const props = { id, data: node.data, type: node.type, selected: false } as unknown as NodeProps<FlowNode>;
	return render(
		<TooltipProvider>
			<ReactFlowProvider>
				<WorkflowMapContext.Provider value={{ ...base, ...context }}>
					<Component {...props} />
				</WorkflowMapContext.Provider>
			</ReactFlowProvider>
		</TooltipProvider>,
	);
}

const mid = () => workflowDemoPlan("midflight", "s1");

const queuedEntry = (issueNumber: number, over: Record<string, unknown> = {}) => ({ id: 7, projectId: "p", issueNumber, reason: "capacity", waitingOn: [], position: 1, createdAt: "2026-12-14T09:00:00Z", active: 5, limit: 5, ...over });

beforeEach(() => {
	installReactFlowDomMocks();
	vi.clearAllMocks();
});

describe("worker and reviewer cards", () => {
	it("worker card shows state, number, title, branch and PR chip", () => {
		renderNode(WorkerNode, mid(), mapId.worker("node-43"));
		expect(screen.getByText("Addressing comments")).toBeInTheDocument();
		expect(screen.getByText("#43")).toBeInTheDocument();
		expect(screen.getByText("Guardar sesión y refrescar token")).toBeInTheDocument();
		expect(screen.getByText("orchestrator/sub-43/root")).toBeInTheDocument();
		expect(screen.getByText("PR #58")).toBeInTheDocument();
	});

	it("worker without branch hides the branch row", () => {
		renderNode(WorkerNode, mid(), mapId.worker("node-44"));
		expect(document.querySelector("svg.lucide-git-branch, [data-icon='git-branch']")).toBeNull();
		expect(screen.queryByText(/orchestrator\/sub/)).toBeNull();
	});

	it("e2e worker shows the only-tests chip", () => {
		renderNode(WorkerNode, mid(), mapId.worker("node-44"));
		expect(screen.getByText("Only tests")).toBeInTheDocument();
	});

	it("working worker shows the progress bar, waiting worker does not", () => {
		const { container, unmount } = renderNode(WorkerNode, mid(), mapId.worker("node-42"));
		expect(container.querySelector(".wf-progress")).not.toBeNull();
		expect(screen.getByText("No PR yet")).toBeInTheDocument();
		unmount();
		const waiting = renderNode(WorkerNode, mid(), mapId.worker("node-44"));
		expect(waiting.container.querySelector(".wf-progress")).toBeNull();
	});

	const withNode = (number: number, over: Record<string, unknown>) => {
		const plan = mid();
		return { ...plan, nodes: plan.nodes.map((n) => (n.subIssue.number === number ? { ...n, ...over } : n)) } as WorkflowPlan;
	};
	const next = (container: HTMLElement) => container.querySelector<HTMLElement>("[data-workflow-next]");

	it("worker whose reviewer asked for changes says which round to fix", () => {
		const { container } = renderNode(WorkerNode, mid(), mapId.worker("node-43"));
		expect(next(container)).toHaveTextContent(/^Next: fix what round \d+ asked for$/);
		expect(next(container)).toHaveAttribute("data-workflow-next", "failure");
		expect(screen.getByRole("button", { name: /#43/ })).toHaveAccessibleDescription(next(container)!.textContent as string);
	});

	it("a working worker has its progress bar and no next line", () => {
		const { container } = renderNode(WorkerNode, mid(), mapId.worker("node-42"));
		expect(next(container)).toBeNull();
	});

	it("worker waiting on the orchestrator says so, with its question in the tooltip", async () => {
		const plan = withNode(42, { displayStatus: "Needs orchestrator", pendingReport: { state: "needs_input", note: "¿Botón oficial o propio?", createdAt: new Date(0).toISOString() } });
		const select = vi.fn();
		const { container } = renderNode(WorkerNode, plan, mapId.worker("node-42"), { select });
		expect(next(container)).toHaveTextContent(/^Waiting for the orchestrator$/);
		fireEvent.focus(next(container)!);
		expect(await screen.findByRole("tooltip")).toHaveTextContent("¿Botón oficial o propio?");
		fireEvent.click(next(container)!);
		expect(select).toHaveBeenCalledWith({ nodeId: mapId.worker("node-42") });
	});

	it("an integrated worker that is still active stays integrated and warns", () => {
		const plan = withNode(41, { activeAfterIntegration: true, displayStatus: "Working", state: "integrated" });
		const { container } = renderNode(WorkerNode, plan, mapId.worker("node-41"));
		expect(screen.getByText("Integrated")).toBeInTheDocument();
		expect(screen.queryByText("Working")).toBeNull();
		expect(next(container)).toHaveTextContent("The worker is still active");
		expect(next(container)).toHaveAttribute("data-workflow-next", "needs-you");
	});

	it("an integrated pill names the branch in its tooltip", async () => {
		const plan = withNode(41, { state: "integrated", displayStatus: "Merged", pr: { ...mid().nodes[0].pr, number: 50, targetBranch: "feat/40-login-social" } });
		const { container } = renderNode(WorkerNode, plan, mapId.worker("node-41"));
		fireEvent.focus(container.querySelector("[data-workflow-status]")!);
		expect(await screen.findByRole("tooltip")).toHaveTextContent("Integrated into the issue branch (feat/40-login-social)");
		expect(container.querySelector("[data-workflow-integrated]")).toBeNull();
	});

	it("a terminated worker whose PR is integrated still says it was integrated", () => {
		const plan = withNode(41, { state: "integrated", displayStatus: "Terminated" });
		const { container } = renderNode(WorkerNode, plan, mapId.worker("node-41"));
		expect(container.querySelector("[data-workflow-integrated]")).toHaveTextContent("Integrated");
	});

	it.each(["Review failed", "Retrying review", "Review cancelled"])("the worker card does not repeat the reviewer's %s", (displayStatus) => {
		const { container } = renderNode(WorkerNode, withNode(42, { displayStatus }), mapId.worker("node-42"));
		expect(container.querySelector("[data-workflow-status]")).toHaveTextContent("Awaiting review");
		expect(next(container)).toHaveTextContent("Waiting for the review");
		expect(container.querySelector("[data-workflow-node]")).not.toHaveAttribute("data-needs-you");
	});

	it("issue node says it waits for your answer while the orchestrator asks, and its plan status otherwise", () => {
		const plan = mid();
		const { unmount } = renderNode(IssueNode, { ...plan, orchestratorWaiting: true }, mapId.issue);
		expect(screen.getByText("Waiting for your answer")).toBeInTheDocument();
		expect(document.querySelector(".wf-tone-needs-you")).not.toBeNull();
		unmount();
		renderNode(IssueNode, plan, mapId.issue);
		expect(screen.queryByText("Waiting for your answer")).toBeNull();
		expect(screen.getByText("In progress")).toBeInTheDocument();
	});

	it("a card whose pill needs the person carries data-needs-you; others do not", () => {
		const plan = mid();
		const { unmount } = renderNode(IssueNode, { ...plan, orchestratorWaiting: true }, mapId.issue);
		expect(document.querySelector('[data-workflow-node="issue"]')).toHaveAttribute("data-needs-you", "true");
		unmount();
		renderNode(IssueNode, plan, mapId.issue);
		expect(document.querySelector('[data-workflow-node="issue"]')).not.toHaveAttribute("data-needs-you");
	});

	it("a worker waiting on the person is marked", () => {
		const plan = mid();
		const worker = { ...plan.nodes.find((n) => n.id === "node-42")!, state: "waiting_human" as const, displayStatus: "" };
		renderNode(WorkerNode, { ...plan, nodes: plan.nodes.map((n) => (n.id === worker.id ? worker : n)) }, mapId.worker("node-42"));
		expect(document.querySelector('[data-workflow-node="worker:node-42"]')).toHaveAttribute("data-needs-you", "true");
	});

	it("a worker whose derived status needs the person (Needs input, Your review) is marked", () => {
		for (const displayStatus of ["Needs input", "Your review"]) {
			const plan = mid();
			const worker = { ...plan.nodes.find((n) => n.id === "node-43")!, displayStatus };
			const { unmount } = renderNode(WorkerNode, { ...plan, nodes: plan.nodes.map((n) => (n.id === worker.id ? worker : n)) }, mapId.worker("node-43"));
			expect(document.querySelector('[data-workflow-node="worker:node-43"]')).toHaveAttribute("data-needs-you", "true");
			unmount();
		}
	});

	it("focus dims a card outside it with the focus value, hover wins, selection and focus members stay lit", () => {
		const focus = new Set([mapId.worker("node-42")]);
		const { unmount } = renderNode(WorkerNode, mid(), mapId.worker("node-43"), { focus });
		expect(document.querySelector('[data-workflow-node="worker:node-43"]')).toHaveAttribute("data-dimmed", "focus");
		unmount();
		const lit = renderNode(WorkerNode, mid(), mapId.worker("node-42"), { focus });
		expect(lit.container.querySelector("[data-workflow-node]")).not.toHaveAttribute("data-dimmed");
		lit.unmount();
		const selected = renderNode(WorkerNode, mid(), mapId.worker("node-43"), { focus, selection: { nodeId: mapId.worker("node-43") } });
		expect(selected.container.querySelector("[data-workflow-node]")).not.toHaveAttribute("data-dimmed");
		selected.unmount();
		const hover = renderNode(WorkerNode, mid(), mapId.worker("node-43"), { focus, related: new Set(["other"]) });
		expect(hover.container.querySelector("[data-workflow-node]")).toHaveAttribute("data-dimmed", "true");
	});

	it("worker pill reads the derived display status, not the timing state", () => {
		const plan = mid();
		const worker = { ...plan.nodes.find((n) => n.subIssue.number === 42)!, state: "working" as const, displayStatus: "Checking" };
		renderNode(WorkerNode, { ...plan, nodes: plan.nodes.map((n) => (n.id === worker.id ? worker : n)) }, mapId.worker("node-42"));
		expect(screen.getByText("Checking")).toBeInTheDocument();
		expect(screen.queryByText("Working")).toBeNull();
	});

	it("scheduled reviewer says so and never says it waits for the PR", () => {
		const plan = mid();
		const nodes = plan.nodes.map((n) =>
			n.subIssue.number === 42 && n.reviewer ? { ...n, reviewer: { ...n.reviewer, state: "waiting_pr" as const, status: "scheduled" as const } } : n,
		);
		renderNode(ReviewerNode, { ...plan, nodes }, mapId.reviewer("node-42"));
		expect(screen.getByText("Scheduled")).toBeInTheDocument();
		expect(screen.queryByText("Waits for the PR")).toBeNull();
	});

	it("reviewer card shows round and commit of the last round", () => {
		renderNode(ReviewerNode, mid(), mapId.reviewer("node-41"));
		expect(screen.getByText("Approved")).toBeInTheDocument();
		expect(screen.getByText("Review of #41")).toBeInTheDocument();
		expect(screen.getByText("Round 1 · 9b21d4e")).toBeInTheDocument();
	});

	it("reviewer without rounds says it starts on PR", () => {
		renderNode(ReviewerNode, mid(), mapId.reviewer("node-42"));
		expect(screen.getByText("Starts when the PR opens")).toBeInTheDocument();
		expect(screen.getByText("No PR yet")).toBeInTheDocument();
	});

	it("a reviewer that failed without a verdict counts its attempts instead of waiting for the PR", () => {
		renderNode(ReviewerNode, workflowDemoPlan("midflight", "s1", { failedReviewer: true }), mapId.reviewer("node-45"));
		expect(screen.getByText("9 attempts without a verdict")).toBeInTheDocument();
		expect(screen.queryByText("Starts when the PR opens")).toBeNull();
	});

	it("reviewer pips reflect each round verdict", () => {
		renderNode(ReviewerNode, workflowDemoPlan("done", "s1"), mapId.reviewer("node-43"));
		const pips = [...document.querySelectorAll("[data-workflow-pip]")];
		expect(pips.map((p) => p.getAttribute("data-workflow-pip"))).toEqual(["changes_requested", "approved"]);
		expect(pips[0]).toHaveAttribute("title", "Round 1: asked for changes");
		expect(pips[1]).toHaveAttribute("title", "Round 2: approved");
		expect(pips[1]).toHaveAttribute("aria-label", "Round 2: approved");
	});

	it("a reviewer with 9 rounds stays one line: 3 chips and a +6 summary", () => {
		const plan = mid();
		const rounds = Array.from({ length: 9 }, (_, i) => ({ round: i + 1, commit: `c${i}`, verdict: i % 2 ? "approved" : "changes_requested" }));
		const nodes = plan.nodes.map((n) => (n.subIssue.number === 41 && n.reviewer ? { ...n, reviewer: { ...n.reviewer, rounds } } : n));
		renderNode(ReviewerNode, { ...plan, nodes } as never, mapId.reviewer("node-41"));
		const chips = [...document.querySelectorAll("[data-workflow-pip]")];
		expect(chips).toHaveLength(3);
		expect(chips.map((c) => c.textContent)).toEqual(["7", "8", "9"]);
		expect(chips[2]).toHaveAttribute("aria-label", "Round 9: asked for changes");
		expect(screen.getByText("+6")).toBeInTheDocument();
	});

	it("a pending round reads as a muted chip", () => {
		const plan = mid();
		const nodes = plan.nodes.map((n) => (n.subIssue.number === 41 && n.reviewer ? { ...n, reviewer: { ...n.reviewer, rounds: [{ round: 1, commit: "abc", verdict: "" }] } } : n));
		renderNode(ReviewerNode, { ...plan, nodes } as never, mapId.reviewer("node-41"));
		expect(document.querySelector("[data-workflow-pip='pending']")).toHaveAttribute("aria-label", "Round 1: pending");
	});

	it("empty agent falls back to the bare role", () => {
		renderNode(ReviewerNode, mid(), mapId.reviewer("node-42"));
		expect(screen.getByText("Reviewer")).toBeInTheDocument();
		expect(screen.queryByText(/Reviewer ·/)).toBeNull();
	});

	it("card names itself for assistive tech and opens on click", () => {
		const select = vi.fn();
		renderNode(WorkerNode, mid(), mapId.worker("node-42"), { select });
		const button = screen.getByRole("button", { name: "#42 Botones de inicio de sesión, Working" });
		fireEvent.click(button);
		expect(select).toHaveBeenCalledWith({ nodeId: mapId.worker("node-42") });
	});

	it("carries no hover colour class and dims through data-dimmed only", () => {
		const { container } = renderNode(WorkerNode, mid(), mapId.worker("node-42"), { related: new Set(["issue"]) });
		const card = container.querySelector("[data-workflow-node]") as HTMLElement;
		expect(card.className).not.toMatch(/hover:/);
		expect(card).toHaveAttribute("data-dimmed", "true");
	});

	it("never dims the selected node", () => {
		const id = mapId.worker("node-42");
		const { container } = renderNode(WorkerNode, mid(), id, { related: new Set(["issue"]), selection: { nodeId: id } });
		const card = container.querySelector("[data-workflow-node]") as HTMLElement;
		expect(card).not.toHaveAttribute("data-dimmed");
		expect(card).toHaveAttribute("data-selected", "true");
	});

	it("hovering and focusing report the hovered id", () => {
		const setHoveredId = vi.fn();
		const id = mapId.worker("node-42");
		const { container } = renderNode(WorkerNode, mid(), id, { setHoveredId });
		const card = container.querySelector("[data-workflow-node]") as HTMLElement;
		fireEvent.pointerEnter(card);
		expect(setHoveredId).toHaveBeenLastCalledWith(id);
		fireEvent.pointerLeave(card);
		expect(setHoveredId).toHaveBeenLastCalledWith(null);
		fireEvent.focus(within(card).getByRole("button", { name: /Botones de inicio de sesión/ }));
		expect(setHoveredId).toHaveBeenLastCalledWith(id);
	});
});

describe("agent footer", () => {
	const unstarted = (): WorkflowPlan => {
		const plan = workflowDemoPlan("created", "s1");
		return { ...plan, nodes: plan.nodes.map((n) => ({ ...n, agent: "", model: "", effort: "" })) };
	};
	const defaults = {
		worker: { agent: "claude-code", model: "claude-sonnet-5-5", effort: "medium" },
		reviewer: { agent: "codex", model: "gpt-5.6-sol", effort: "high" },
		orchestrator: { agent: "claude-code", model: "claude-opus-5-5", effort: "high" },
	};
	const footer = (container: HTMLElement) => container.querySelector("[data-workflow-footer]") as HTMLElement;
	const line = (container: HTMLElement) => container.querySelector("[data-workflow-footer-line]") as HTMLElement;
	const tooltip = async (container: HTMLElement) => {
		fireEvent.focus(footer(container));
		return screen.findByRole("tooltip");
	};

	it("worker shows agent and model on one line, the rest in the tooltip", async () => {
		const plan = mid();
		const nodes = plan.nodes.map((n) => (n.subIssue.number === 42 ? { ...n, agent: "codex", model: "gpt-5.6-sol", effort: "high" } : n));
		const { container } = renderNode(WorkerNode, { ...plan, nodes }, mapId.worker("node-42"));
		expect(line(container)).toHaveTextContent(/^Codex · gpt-5.6-sol$/);
		expect(await tooltip(container)).toHaveTextContent("Worker · Codex · gpt-5.6-sol · high reasoning");
	});

	it("an unstarted worker falls back to the project's configured agent and model", () => {
		const { container } = renderNode(WorkerNode, unstarted(), mapId.worker("node-41"), { agentDefaults: defaults });
		expect(line(container)).toHaveTextContent(/^Claude Code · claude-sonnet-5-5$/);
		expect(line(container).querySelector(".font-mono")).toHaveTextContent("claude-sonnet-5-5");
	});

	it("shows only the role when nothing is known", () => {
		const { container } = renderNode(WorkerNode, unstarted(), mapId.worker("node-41"));
		expect(line(container)).toHaveTextContent(/^Worker$/);
	});

	it("reviewer falls back to the configured reviewer agent and model", () => {
		const { container } = renderNode(ReviewerNode, unstarted(), mapId.reviewer("node-41"), { agentDefaults: defaults });
		expect(line(container)).toHaveTextContent(/^Codex · gpt-5.6-sol$/);
	});

	it("the issue card keeps the orchestrator role on its line", () => {
		const { container } = renderNode(IssueNode, mid(), "issue", { agentDefaults: defaults, orchestratorAgent: "claude-code" });
		expect(line(container)).toHaveTextContent(/^Orchestrator · Claude Code · claude-opus-5-5$/);
	});

	it("never cuts the line with an ellipsis", () => {
		const { container } = renderNode(WorkerNode, unstarted(), mapId.worker("node-41"), { agentDefaults: defaults });
		expect(line(container).className).not.toContain("truncate");
		expect(line(container).className).toContain("break-words");
	});

	it("clicking the footer opens the card", () => {
		const select = vi.fn();
		const { container } = renderNode(WorkerNode, unstarted(), mapId.worker("node-41"), { select });
		fireEvent.click(footer(container));
		expect(select).toHaveBeenCalledWith({ nodeId: mapId.worker("node-41") });
	});
});

describe("issue, final PR, sync and end nodes", () => {
	it("issue card shows issue number, title and plan status", () => {
		renderNode(IssueNode, mid(), "issue");
		expect(screen.getByText("#40")).toBeInTheDocument();
		expect(screen.getByText("Inicio de sesión con Google y GitHub")).toBeInTheDocument();
		expect(screen.getByText("In progress")).toBeInTheDocument();
		expect(screen.getByText(/^Orchestrator/)).toBeInTheDocument();
		expect(screen.getByText("feat/40-login-social")).toBeInTheDocument();
	});

	it("final card without a PR says not opened yet", () => {
		renderNode(FinalPrNode, { ...mid(), finalPr: null }, "final");
		expect(screen.getByText("Not opened yet")).toBeInTheDocument();
		expect(screen.getByText("Final PR to main")).toBeInTheDocument();
	});

	it("final card shows draft state and closes count", () => {
		renderNode(FinalPrNode, mid(), "final");
		expect(screen.getByText("Draft")).toBeInTheDocument();
		expect(screen.getByText("#55")).toBeInTheDocument();
		expect(screen.getByText("Closes 5")).toBeInTheDocument();
		expect(screen.getByText("You integrate it")).toBeInTheDocument();
		expect(screen.getByText("feat/40-login-social → main")).toBeInTheDocument();
	});

	it("sync ghost is marked ghost and idle", () => {
		const { container } = renderNode(SyncNode, mid(), "sync");
		expect(container.querySelector("[data-ghost='true']")).not.toBeNull();
		expect(screen.getByText("Not needed yet")).toBeInTheDocument();
		expect(screen.getByText("merge, never rebase")).toBeInTheDocument();
	});

	it("sync card says syncing while the plan is syncing", () => {
		renderNode(SyncNode, { ...mid(), status: "syncing" }, "sync");
		expect(screen.getByText("Syncing")).toBeInTheDocument();
	});

	it("real sync node replaces the ghost text with its state", () => {
		const plan = mid();
		const sync = { ...plan.nodes[0], id: "node-sync", kind: "sync" as const, position: 99, state: "working" as const, reviewer: null, dependsOn: [], dependencies: [] };
		const { container } = renderNode(SyncNode, { ...plan, nodes: [...plan.nodes, sync] }, "sync");
		expect(container.querySelector("[data-ghost='true']")).toBeNull();
		expect(screen.getByText("Working")).toBeInTheDocument();
	});

	it("a real sync node waiting on the person carries the needs-you mark", () => {
		const plan = mid();
		const sync = { ...plan.nodes[0], id: "node-sync", kind: "sync" as const, position: 99, state: "waiting_human" as const, displayStatus: "Needs input", reviewer: null, dependsOn: [], dependencies: [] };
		renderNode(SyncNode, { ...plan, nodes: [...plan.nodes, sync] }, "sync");
		expect(document.querySelector('[data-workflow-node="sync"]')).toHaveAttribute("data-needs-you", "true");
	});

	it("end node is a circle labelled main with an accessible name", () => {
		renderNode(EndNode, mid(), "end");
		expect(screen.getByText("main")).toBeInTheDocument();
		expect(screen.getByRole("button", { name: "Merged into main · pending" })).toBeInTheDocument();
	});

	it("end node text changes when the plan is integrated", () => {
		renderNode(EndNode, workflowDemoPlan("done", "s1"), "end");
		expect(screen.getByRole("button", { name: "Merged into main" })).toBeInTheDocument();
	});

	it("says a queued worker waits for a free place", () => {
		renderNode(WorkerNode, workflowDemoPlan("created", "s1"), mapId.worker("node-41"), { queue: [queuedEntry(41)] as never });
		expect(screen.getByText("Waiting for a free place (5 of 5 workers)")).toBeInTheDocument();
	});

	it("says nothing about the queue for a worker that is not in it", () => {
		renderNode(WorkerNode, workflowDemoPlan("created", "s1"), mapId.worker("node-41"), { queue: [] });
		expect(screen.queryByText(/free place/)).not.toBeInTheDocument();
	});
});

describe("status pills stay inside their card", () => {
	const pill = (container: HTMLElement) => container.querySelector<HTMLElement>("[data-workflow-status]")!;
	const label = (container: HTMLElement) => container.querySelector<HTMLElement>("[data-workflow-status-label]")!;

	it.each([
		["worker", WorkerNode, mapId.worker("node-42")],
		["reviewer", ReviewerNode, mapId.reviewer("node-42")],
	] as const)("the %s card's pill wraps a long label instead of cutting it", (_kind, Component, id) => {
		const { container } = renderNode(Component, mid(), id);
		expect(pill(container)).toHaveClass("min-w-0", "max-w-full");
		expect(label(container)).toHaveClass("min-w-0", "break-words");
		expect(label(container)).not.toHaveClass("truncate");
		expect(pill(container).parentElement).toHaveClass("min-w-0", "flex-1");
	});

	it("the time next to the pill never shrinks under it", () => {
		const { container } = renderNode(WorkerNode, mid(), mapId.worker("node-42"));
		expect(pill(container).nextElementSibling).toHaveClass("shrink-0", "whitespace-nowrap");
	});
});

describe("reviewer card after a failed pass with denied commands", () => {
	const failed = () => workflowDemoPlan("midflight", "s1", { failedReviewer: true });
	const id = mapId.reviewer("node-45");

	it("shows the count and the kinds, clamped, and describes the card button with the whole text", () => {
		renderNode(ReviewerNode, failed(), id);
		const denials = screen.getByTestId("reviewer-denials");
		expect(denials).toHaveTextContent("14 commands were blocked.");
		expect(denials).toHaveTextContent("git diff, git log");
		expect(denials).toHaveClass("line-clamp-4");
		// The card's muted grey is under 4.5:1 on white.
		expect(denials).toHaveClass("text-foreground");
		expect(screen.getByRole("button", { name: /Review of #45/ })).toHaveAccessibleDescription(denials.textContent as string);
		expect(denials.textContent).toContain("other commands.");
	});

	it("shows nothing about commands when none was denied", () => {
		const plan = failed();
		const reviewer = plan.nodes.find((n) => n.subIssue.number === 45)?.reviewer;
		if (reviewer?.lastFailure) reviewer.lastFailure = { reason: reviewer.lastFailure.reason, at: reviewer.lastFailure.at };
		renderNode(ReviewerNode, plan, id);
		expect(screen.queryByTestId("reviewer-denials")).toBeNull();
		expect(screen.getByRole("button", { name: /Review of #45/ })).not.toHaveAttribute("aria-describedby");
	});
});
