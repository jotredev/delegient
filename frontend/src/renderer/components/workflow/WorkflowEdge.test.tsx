import { render } from "@testing-library/react";
import type { EdgeProps } from "@xyflow/react";
import { describe, expect, it } from "vitest";
import type { MapEdgeData } from "../../lib/workflow-graph";
import { WorkflowMapContext, type WorkflowMapContextValue } from "./WorkflowMapContext";
import { WorkflowEdge, type FlowEdge } from "./WorkflowEdge";

const ctx: WorkflowMapContextValue = {
	selection: null,
	select: () => undefined,
	hoveredId: null,
	setHoveredId: () => undefined,
	related: null,
	orientation: "horizontal",
	goToChat: () => undefined,
	now: 0,
	railX: 300,
	agentDefaults: {},
	orchestratorAgent: "",
};

function edge(data: MapEdgeData, context: Partial<WorkflowMapContextValue> = {}) {
	const props = { id: "e", source: "a", target: "b", sourceX: 0, sourceY: 10, targetX: 100, targetY: 50, data } as unknown as EdgeProps<FlowEdge>;
	const view = render(
		<svg>
			<WorkflowMapContext.Provider value={{ ...ctx, ...context }}>
				<WorkflowEdge {...props} />
			</WorkflowMapContext.Provider>
		</svg>,
	);
	return view.container.querySelector("path") as SVGPathElement;
}

const plain = (kind: MapEdgeData["kind"], integrated = false): MapEdgeData => ({ kind, integrated, pulse: "none" });

describe("WorkflowEdge", () => {
	it("plan edge is a solid neutral path", () => {
		const path = edge(plain("plan"));
		expect(path.getAttribute("stroke")).toBe("var(--wf-edge)");
		expect(path.getAttribute("stroke-dasharray")).toBeNull();
		expect(path.getAttribute("d")).toBe("M0 10 C50 10 50 50 100 50");
	});

	it("merge edge is solid purple when integrated and dashed neutral otherwise", () => {
		const done = edge(plain("merge", true));
		expect(done.getAttribute("stroke")).toBe("var(--sb-purple)");
		expect(done.getAttribute("stroke-dasharray")).toBeNull();
		const open = edge(plain("merge", false));
		expect(open.getAttribute("stroke")).toBe("var(--wf-edge)");
		expect(open.getAttribute("stroke-dasharray")).toBe("5 4");
	});

	it("return edge is dashed red", () => {
		const path = edge(plain("return"));
		expect(path.getAttribute("stroke")).toBe("var(--sb-coral)");
		expect(path.getAttribute("stroke-dasharray")).toBe("5 4");
	});

	it("no marker end is rendered", () => {
		const path = edge(plain("plan"));
		expect(path.getAttribute("marker-end")).toBeNull();
		expect(path.closest("svg")?.querySelector("marker")).toBeNull();
	});

	it("edges are dimmed when the hovered node is unrelated", () => {
		expect(edge(plain("plan"), { hoveredId: "zzz" })).toHaveAttribute("data-dimmed", "true");
		expect(edge(plain("plan"), { hoveredId: "a" })).not.toHaveAttribute("data-dimmed");
	});

	it("uses the rail path in vertical orientation", () => {
		const path = edge(plain("merge"), { orientation: "vertical" });
		expect(path.getAttribute("d")).toBe("M0 10 H292 Q300 10 300 18 V42 Q300 50 292 50 H100");
	});
});
