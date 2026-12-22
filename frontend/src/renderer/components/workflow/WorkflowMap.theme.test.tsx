import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { render } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { workflowDemoPlan } from "../../dev/workflow-demo-fixture";
import { buildWorkflowGraph, mapId } from "../../lib/workflow-graph";
import { installReactFlowDomMocks } from "../../test/react-flow-test-utils";
import { TooltipProvider } from "../ui/tooltip";
import { ReactFlowProvider, type NodeProps } from "@xyflow/react";
import { WorkflowMapContext, type FlowNode } from "./WorkflowMapContext";
import { WorkerNode } from "./WorkerNode";

const dir = __dirname;
const sources = readdirSync(dir).filter((f) => /\.(tsx?|css)$/.test(f) && !/\.test\./.test(f));
const css = readFileSync(join(dir, "workflow-map.css"), "utf8");

describe("workflow map theme rules", () => {
	it("has no hard-coded colours in workflow css or components", () => {
		for (const file of sources) {
			const text = readFileSync(join(dir, file), "utf8");
			expect(text, file).not.toMatch(/(^|[^\w&$])#[0-9a-fA-F]{3,8}\b/m);
			expect(text, file).not.toMatch(/\brgba?\(/);
			expect(text, file).not.toMatch(/\bhsla?\(/);
		}
	});

	it("hides the handle dots in the vertical orientation", () => {
		expect(css).toMatch(/\[data-orientation="vertical"\][^{]*\.wf-handle[^{]*\{[^}]*opacity:\s*0/);
	});

	it("turns off transitions and the progress slide under reduced motion", () => {
		const block = css.slice(css.indexOf("@media (prefers-reduced-motion: reduce)"));
		expect(block).toMatch(/\.wf-dim/);
		expect(block).toMatch(/\.wf-edge/);
		expect(block).toMatch(/\.wf-pulse/);
		expect(block).toMatch(/transition:\s*none/);
		expect(block).toMatch(/\.wf-progress > i[^}]*animation:\s*none/);
	});

	it("dims focus lighter than hover, marks needs-you cards in amber, and the selection ring wins", () => {
		expect(css).toMatch(/\.wf-dim\[data-dimmed="focus"\]:not\(\[data-selected="true"\]\)\s*\{[^}]*opacity:\s*0\.55/);
		expect(css).toMatch(/\.wf-edge\[data-dimmed="focus"\]\s*\{[^}]*opacity:\s*0\.35/);
		expect(css).toMatch(/\.wf-card\[data-needs-you="true"\]:not\(\[data-selected="true"\]\)\s*\{[^}]*var\(--sb-amber\)/);
	});

	it("never adds scrolling containers", () => {
		expect(css).not.toMatch(/overflow(-[xy])?:\s*(scroll|auto)/);
	});

	it("lets cards hold the board's colours only through tokens", () => {
		expect(css).toMatch(/var\(--sb-card\)/);
		expect(css).toMatch(/var\(--sb-lane\)/);
	});

	it("long titles carry the two-line clamp", () => {
		installReactFlowDomMocks();
		const plan = workflowDemoPlan("long", "s1");
		const node = buildWorkflowGraph(plan, "horizontal").nodes.find((n) => n.id === mapId.worker(plan.nodes[0].id));
		if (!node) throw new Error("no node");
		const { container } = render(
			<TooltipProvider>
				<ReactFlowProvider>
					<WorkflowMapContext.Provider
						value={{
							selection: null, select: () => undefined, hoveredId: null, setHoveredId: () => undefined, related: null, focus: null,
							orientation: "horizontal", goToChat: () => undefined, now: Date.now(), railX: 0, agentDefaults: {}, orchestratorAgent: "", tabStopId: "", queue: [],
						}}
					>
						<WorkerNode {...({ data: node.data, id: node.id } as unknown as NodeProps<FlowNode>)} />
					</WorkflowMapContext.Provider>
				</ReactFlowProvider>
			</TooltipProvider>,
		);
		expect(container.querySelector(".line-clamp-2")).not.toBeNull();
	});
});
