import { ReactFlowProvider, type NodeProps } from "@xyflow/react";
import { fireEvent, render, screen, within } from "@testing-library/react";
import type { ComponentType } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { workflowDemoPlan, type WorkflowPlan } from "../../dev/workflow-demo-fixture";
import en from "../../i18n/en.json";
import es from "../../i18n/es.json";
import { buildWorkflowGraph, mapId } from "../../lib/workflow-graph";
import { installReactFlowDomMocks } from "../../test/react-flow-test-utils";
import { TooltipProvider } from "../ui/tooltip";
import { CiNode } from "./CiNode";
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
		expect(screen.getByText("Fixing comments")).toBeInTheDocument();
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
		expect(screen.getByText("Needs you")).toBeInTheDocument();
		expect(document.querySelector(".wf-tone-needs-you")).not.toBeNull();
		unmount();
		renderNode(IssueNode, plan, mapId.issue);
		expect(screen.queryByText("Needs you")).toBeNull();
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

	const pillText = () => document.querySelector("[data-workflow-status-label]")?.textContent;

	it("a part that ended without a PR reads as done, whatever its closed session says", () => {
		const plan = withNode(42, { state: "done", displayStatus: "Exited" });
		renderNode(WorkerNode, plan, mapId.worker("node-42"));
		expect(pillText()).toBe("Done");
		expect(screen.queryByText("Exited")).toBeNull();
	});

	it("a worker waiting on a background task keeps its own pill", () => {
		renderNode(WorkerNode, withNode(42, { displayStatus: "Background task" }), mapId.worker("node-42"));
		expect(pillText()).toBe("Background task");
		expect(document.querySelector("[data-workflow-status]")).toHaveClass("wf-tone-working");
	});

	const reviewWith = (over: Record<string, unknown>, finalPrState = "open") => {
		const plan = mid();
		return {
			...plan,
			finalPr: { ...plan.finalPr!, state: finalPrState },
			finalReview: { ...plan.finalReview!, agent: "codex", ...over },
		} as WorkflowPlan;
	};
	const rounds = (...verdicts: string[]) => verdicts.map((verdict, i) => ({ round: i + 1, commit: `c${i}abcdefgh`, verdict }));
	const note = () => document.querySelector("[data-workflow-reviewer-note]")?.textContent ?? "";
	const pips = () => [...document.querySelectorAll("[data-workflow-pip]")];
	const review = (plan: WorkflowPlan, context: Partial<WorkflowMapContextValue> = {}) => renderNode(ReviewerNode, plan, mapId.review, context);

	it.each([
		["no_pr", [], "Not requested", "Delegient asks for it when the work is ready"],
		["scheduled", [], "Scheduled", "Starts shortly"],
		["reviewing", [], "Reviewing", "Reviewing round 1"],
		["reviewing", ["changes_requested"], "Reviewing", "Reviewing round 2"],
		["changes_requested", [], "Asked for changes", "The reviewer asked for changes"],
		["approved", [], "Approved", "The reviewer approved"],
		["cancelled", [], "Cancelled", "Review cancelled"],
	] as const)("a final review that is %s with rounds %j says so", (status, verdicts, pill, text) => {
		review(reviewWith({ status, rounds: rounds(...verdicts) }));
		expect(pillText()).toBe(pill);
		expect(note()).toBe(text);
		expect(screen.getByRole("button", { name: `Review of the final PR for #40, ${pill}` })).toHaveAccessibleDescription(text);
	});

	it("a merged final PR nobody reviewed says so", () => {
		review(reviewWith({ status: "no_pr" }, "merged"));
		expect(pillText()).toBe("No review");
		expect(note()).toBe("The PR was not reviewed");
	});

	it("is titled Review, keeps the number in its tooltip, and shows the last round", async () => {
		review(reviewWith({ status: "approved", rounds: [{ round: 1, commit: "9b21d4e00", verdict: "approved" }] }));
		expect(screen.getByText("round 1 · 9b21d4e")).toHaveClass("tabular-nums", "whitespace-nowrap");
		fireEvent.focus(screen.getByText("Review"));
		expect(await screen.findByRole("tooltip")).toHaveTextContent("Review of the final PR for #40");
	});

	it("round squares are coral, green and, for the round in progress, outlined blue", () => {
		review(reviewWith({ status: "reviewing", rounds: rounds("changes_requested", "approved", "") }));
		const [changes, approved, running] = pips();
		expect(changes).toHaveClass("wf-tone-failure");
		expect(changes).toHaveAttribute("title", "Round 1: asked for changes");
		expect(approved).toHaveClass("wf-tone-ready");
		expect(approved).toHaveAttribute("aria-label", "Round 2: approved");
		expect(running).toHaveClass("wf-tone-working", "outline-solid");
		expect(running).toHaveAttribute("data-workflow-pip", "running");
		expect(note()).toBe("");
	});

	it("an open round nobody is running reads as a muted square", () => {
		review(reviewWith({ status: "cancelled", rounds: rounds("") }));
		expect(pips()[0]).toHaveAttribute("data-workflow-pip", "pending");
		expect(pips()[0]).not.toHaveClass("wf-tone-working");
		expect(note()).toBe("Review cancelled");
	});

	it("a reviewer with 9 rounds shows the last ones that fit and lists the rest in the tooltip", async () => {
		const verdicts = Array.from({ length: 9 }, (_, i) => (i % 2 ? "approved" : "changes_requested"));
		review(reviewWith({ status: "approved", rounds: rounds(...verdicts) }));
		expect(pips().map((c) => c.textContent)).toEqual(["5", "6", "7", "8", "9"]);
		const more = screen.getByText("+4");
		expect(more).toHaveAccessibleName(/Round 1: asked for changes.*Round 4: approved/);
		fireEvent.focus(more);
		expect(await screen.findByRole("tooltip")).toHaveTextContent("Round 4: approved");
	});

	it("four rounds fit without a +N", () => {
		review(reviewWith({ status: "approved", rounds: rounds("approved", "approved", "approved", "approved") }));
		expect(pips()).toHaveLength(4);
		expect(document.querySelector("[data-workflow-more-rounds]")).toBeNull();
	});

	it("the foot names only the agent; the model and reasoning stay in the tooltip", async () => {
		const agentDefaults = { reviewer: { agent: "codex", model: "gpt-5.6-sol", effort: "high" } };
		const { container } = review(reviewWith({}), { agentDefaults });
		expect(container.querySelector("[data-workflow-footer-line]")).toHaveTextContent(/^Codex$/);
		fireEvent.focus(container.querySelector("[data-workflow-footer]")!);
		expect(await screen.findByRole("tooltip")).toHaveTextContent("Reviewer · Codex · gpt-5.6-sol · high reasoning");
	});

	it("empty agent falls back to the bare role", () => {
		review(mid());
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
		const { container } = renderNode(ReviewerNode, unstarted(), mapId.review, { agentDefaults: defaults });
		expect(line(container)).toHaveTextContent(/^Codex$/);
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
		expect(screen.getByText("Not needed")).toBeInTheDocument();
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
		["reviewer", ReviewerNode, mapId.review],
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

describe("reviewer card after a failed pass", () => {
	// The demo's stuck lane, moved to the final PR: the only review the map draws.
	const failed = () => {
		const plan = workflowDemoPlan("midflight", "s1", { failedReviewer: true });
		plan.finalReview = plan.nodes.find((n) => n.subIssue.number === 45)!.reviewer;
		return plan;
	};
	const id = mapId.review;
	const card = () => screen.getByRole("button", { name: "Review of the final PR for #40, Stuck" });

	it("is Stuck with an amber pill, the reason on the next line and the denied commands", () => {
		const { container } = renderNode(ReviewerNode, failed(), id);
		expect(container.querySelector("[data-workflow-status]")).toHaveClass("wf-tone-needs-you");
		expect(container.querySelector("[data-workflow-node]")).toHaveAttribute("data-needs-you", "true");
		const next = container.querySelector("[data-workflow-next]")!;
		expect(next).toHaveAttribute("data-workflow-next", "needs-you");
		expect(next).toHaveTextContent("9 attempts without a verdict. Last reason:");
		expect(screen.queryByText("Starts when the PR opens")).toBeNull();
		const denials = screen.getByTestId("reviewer-denials");
		// The card keeps the count; the kinds are in its tooltip and in the panel.
		expect(denials).toHaveTextContent(/^14 commands were blocked\.$/);
		expect(denials).not.toHaveTextContent("git diff");
		expect(denials.className).not.toContain("line-clamp");
		expect(card()).toHaveAccessibleDescription(`${next.textContent} ${denials.textContent}`);
	});

	it("the card's blocked count lists the kinds in its tooltip", async () => {
		renderNode(ReviewerNode, failed(), id);
		fireEvent.focus(screen.getByTestId("reviewer-denials"));
		expect(await screen.findByRole("tooltip")).toHaveTextContent("git diff, git log");
	});

	it("«See what happened» selects the reviewer, and is not inside the card's button", () => {
		const select = vi.fn();
		renderNode(ReviewerNode, failed(), id, { select, tabStopId: id });
		const button = screen.getByRole("button", { name: "See what happened" });
		expect(button.parentElement!.closest("button")).toBeNull();
		expect(button).toHaveClass("pointer-events-auto", "z-10");
		expect(button).toHaveAttribute("tabindex", "0");
		fireEvent.click(button);
		expect(select).toHaveBeenCalledWith({ nodeId: id });
	});

	it("a retrying reviewer says Retrying, without the needs-you flag or the button, since nothing waits on the person", () => {
		const plan = failed();
		plan.finalReview!.status = "retrying";
		const { container } = renderNode(ReviewerNode, plan, id);
		expect(container.querySelector("[data-workflow-status]")).toHaveTextContent("Retrying");
		expect(container.querySelector("[data-workflow-status]")).toHaveClass("wf-tone-in-review");
		expect(container.querySelector("[data-workflow-node]")).not.toHaveAttribute("data-needs-you");
		const next = container.querySelector("[data-workflow-next]")!;
		expect(next).toHaveAttribute("data-workflow-next", "in-review");
		expect(next).toHaveTextContent(/It is retrying\.$/);
		expect(screen.queryByRole("button", { name: "See what happened" })).toBeNull();
	});

	it("shows nothing about commands when none was denied", () => {
		const plan = failed();
		const reviewer = plan.finalReview;
		if (reviewer?.lastFailure) reviewer.lastFailure = { reason: reviewer.lastFailure.reason, at: reviewer.lastFailure.at };
		renderNode(ReviewerNode, plan, id);
		expect(screen.queryByTestId("reviewer-denials")).toBeNull();
	});

	it("a healthy reviewer has no button and no next line", () => {
		const { container } = renderNode(ReviewerNode, mid(), id);
		expect(screen.queryByRole("button", { name: "See what happened" })).toBeNull();
		expect(container.querySelector("[data-workflow-next]")).toBeNull();
	});
});

describe("card times", () => {
	const MINUTE = 60_000;
	const time = (container: HTMLElement) => container.querySelector("[data-workflow-status]")?.nextElementSibling;
	const ago = (ms: number) => new Date(base.now - ms).toISOString();

	it.each([
		["the first minute", 0, "1m"],
		["the end of the first minute", MINUTE - 1, "1m"],
		["minutes", 59 * MINUTE, "59m"],
		["hours", 23 * 60 * MINUTE, "23h"],
		["days", 28 * 24 * 60 * MINUTE, "28d"],
	])("the issue and worker cards show the same short time for %s", (_, elapsed, expected) => {
		const plan = mid();
		const issue = renderNode(IssueNode, { ...plan, startedAt: ago(elapsed) }, mapId.issue);
		expect(time(issue.container)?.textContent).toBe(expected);
		issue.unmount();
		const nodes = plan.nodes.map((node) => (node.id === "node-43" ? { ...node, stateSince: ago(elapsed) } : node));
		const worker = renderNode(WorkerNode, { ...plan, nodes }, mapId.worker("node-43"));
		expect(time(worker.container)?.textContent).toBe(expected);
	});
});

describe("short map labels", () => {
	// The exact table of issue #166: a longer text pushes the card's time to a second line.
	it.each([
		["workflow.plan.planning", "Planeando", "Planning"],
		["workflow.plan.running", "En curso", "In progress"],
		["workflow.plan.syncing", "Sincronizando", "Syncing"],
		["workflow.plan.waitingForYou", "Te necesita", "Needs you"],
		["workflow.plan.ready", "Listo para ti", "Ready for you"],
		["workflow.plan.integrated", "Integrado", "Merged"],
		["workflow.plan.abandoned", "Abandonado", "Abandoned"],
		["workflow.sync.idle", "No hace falta", "Not needed"],
	] as const)("%s is «%s» in Spanish and «%s» in English", (key, spanish, english) => {
		expect(es[key]).toBe(spanish);
		expect(en[key]).toBe(english);
	});
});

describe("texts from the project's workflow settings", () => {
	const finalPlan = (over: Partial<WorkflowPlan>, review: Record<string, unknown> = {}) => {
		const plan = mid();
		return { ...plan, ...over, finalReview: { ...plan.finalReview!, ...review } } as WorkflowPlan;
	};
	const rounds = [{ round: 1, commit: "9b21d4e00", verdict: "changes_requested" }];

	it.each([
		[3, "Round 1 of 3 · 9b21d4e"],
		[0, "Round 1 · no limit · 9b21d4e"],
	])("a correction round with limit %i reads %s", (correctionLimit, text) => {
		renderNode(ReviewerNode, finalPlan({}, { status: "changes_requested", rounds, correctionRound: 1, correctionLimit }), mapId.review);
		expect(screen.getByText(text)).toBeInTheDocument();
	});

	it("a review nobody asked for yet says who asks for it", () => {
		renderNode(ReviewerNode, finalPlan({ autoReview: false }, { status: "no_pr", rounds: [] }), mapId.review);
		expect(screen.getByText("You ask for it")).toBeInTheDocument();
	});

	it.each([
		[true, "Delegient integrates it"],
		[false, "You integrate it"],
	])("the final PR with automatic integration %s says %s", (autoMerge, text) => {
		renderNode(FinalPrNode, finalPlan({ autoMerge }), "final");
		expect(screen.getByText(text)).toBeInTheDocument();
	});
});

describe("CI card", () => {
	const ciPlan = (statuses: string[]) => {
		const plan = mid();
		const checks = statuses.map((status, i) => ({ name: `job ${i}`, status, conclusion: "", url: "", commit: "c" }));
		return { ...plan, finalPr: { ...plan.finalPr!, ci: "pending", checks } } as unknown as WorkflowPlan;
	};
	const rows = () => [...document.querySelectorAll("[data-workflow-checks] li")];

	it("with no check says it waits and lists nothing", () => {
		renderNode(CiNode, ciPlan([]), "ci");
		expect(rows()).toHaveLength(0);
	});

	it("with three checks shows them all and how many passed", () => {
		renderNode(CiNode, ciPlan(["passed", "in_progress", "queued"]), "ci");
		expect(rows()).toHaveLength(3);
		expect(screen.getByText("1 of 3 green")).toBeInTheDocument();
		expect(screen.getByRole("button", { name: /CI of the final PR for #40, Running/ })).toBeInTheDocument();
		expect(screen.queryByText(/more$/)).toBeNull();
	});

	it("with more than twenty shows the failing and running ones and counts the rest", () => {
		const statuses = [...Array<string>(20).fill("passed"), "in_progress", "failed", "failed"];
		renderNode(CiNode, ciPlan(statuses), "ci");
		expect(rows().map((row) => row.getAttribute("data-check-status"))).toEqual(["failed", "failed", "in_progress", "passed", "passed"]);
		expect(screen.getByText("and 18 more")).toBeInTheDocument();
		expect(screen.getByRole("button", { name: /Failing/ })).toBeInTheDocument();
	});
});
