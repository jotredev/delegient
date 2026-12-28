import { render } from "@testing-library/react";
import type { EdgeProps } from "@xyflow/react";
import { describe, expect, it, vi } from "vitest";

vi.mock("@xyflow/react", async (importOriginal) => ({
	...(await importOriginal<typeof import("@xyflow/react")>()),
	EdgeLabelRenderer: ({ children }: { children: React.ReactNode }) => <>{children}</>,
}));
import type { MapEdgeData } from "../../lib/workflow-graph";
import { installReactFlowDomMocks } from "../../test/react-flow-test-utils";
import { WorkflowMapContext, type WorkflowMapContextValue } from "./WorkflowMapContext";
import { WorkflowEdge, type FlowEdge } from "./WorkflowEdge";

installReactFlowDomMocks();

const ctx: WorkflowMapContextValue = {
	selection: null,
	select: () => undefined,
	hoveredId: null,
	setHoveredId: () => undefined,
	related: null,
	focus: null,
	orientation: "horizontal",
	goToChat: () => undefined,
	now: 0,
	railX: 300,
	agentDefaults: {},
	orchestratorAgent: "",
	tabStopId: "",
	queue: [],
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

	it("with focus on, an edge touching no active card dims lighter; hover wins over focus", () => {
		const focus = new Set(["x"]);
		expect(edge(plain("plan"), { focus })).toHaveAttribute("data-dimmed", "focus");
		expect(edge(plain("plan"), { focus: new Set(["a"]) })).not.toHaveAttribute("data-dimmed");
		expect(edge(plain("plan"), { focus, hoveredId: "zzz" })).toHaveAttribute("data-dimmed", "true");
		expect(edge(plain("plan"), { focus, hoveredId: "a" })).not.toHaveAttribute("data-dimmed");
	});

	it("the return edge shows its label with the worker number, and the label takes no pointer events", () => {
		edge({ kind: "return", integrated: false, pulse: "none", workerNumber: 43 });
		const label = document.querySelector("[data-workflow-return-label]") as HTMLElement;
		expect(label).toHaveTextContent("Asked for changes · back to #43");
		expect(label.getAttribute("class")).toContain("pointer-events-none");
		expect(label.style.transform).toContain("translate(-50%, -50%)");
	});

	it("only working and return edges render pulses", () => {
		edge({ kind: "plan", integrated: false, pulse: "none" });
		expect(document.querySelector("[data-workflow-pulse]")).toBeNull();
		document.body.innerHTML = "";
		edge({ kind: "plan", integrated: false, pulse: "working" });
		expect(document.querySelectorAll("[data-workflow-pulse='working']")).toHaveLength(1);
		document.body.innerHTML = "";
		edge({ kind: "return", integrated: false, pulse: "return", workerNumber: 43 });
		expect(document.querySelectorAll("[data-workflow-pulse='return']")).toHaveLength(2);
	});

	it("runs plan and merge lines along their bus, merge drawn from the final PR end", () => {
		const bus = { plan: 20, merge: 80 };
		expect(edge(plain("plan"), { bus }).getAttribute("d")).toBe("M0 10 H20 V50 H100");
		expect(edge(plain("merge"), { bus }).getAttribute("d")).toBe("M100 50 H80 V10 H0");
		expect(edge(plain("review"), { bus }).getAttribute("d")).toBe("M0 10 C50 10 50 50 100 50");
	});

	it("uses the rail path in vertical orientation", () => {
		const path = edge(plain("merge"), { orientation: "vertical" });
		expect(path.getAttribute("d")).toBe("M0 10 H292 Q300 10 300 18 V42 Q300 50 292 50 H100");
	});
});
