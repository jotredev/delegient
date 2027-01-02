import { describe, expect, it } from "vitest";
import { buildWorkflowGraph } from "./workflow-graph";
import { layoutWorkflow, PREVIEW_WORKER_SLOT } from "./workflow-layout";
import { previewParts, previewScenes, type PreviewSettings } from "./workflow-preview";

const labels = { issueTitle: "Add payments", singleTitle: "All of payments", fixTitle: "Review fixes", partTitle: (i: number) => `Part ${i + 1}` };
const defaults: PreviewSettings = { workers: 5, join: true, autoReview: true, rounds: 3, autoMerge: false };
const scenesFor = (settings: Partial<PreviewSettings>) => previewScenes({ ...defaults, ...settings }, labels, 0);
const steps = (settings: Partial<PreviewSettings>) => [...new Set(scenesFor(settings).map((scene) => scene.step))];

describe("previewScenes", () => {
	it.each([1, 3, 5, 10, 20, 0])("draws as many workers as %i allows, from issue to main", (workers) => {
		const scenes = scenesFor({ workers });
		expect(scenes[1].plan.nodes).toHaveLength(previewParts(workers));
		expect(scenes[1].working).toBe(previewParts(workers));
		expect(scenes[0].plan.status).toBe("planning");
		expect(scenes.at(-1)!.plan.status).toBe("integrated");
		expect(scenes.at(-1)!.plan.finalPr?.state).toBe("merged");
	});

	it("has no joining step and no extra card with a single worker", () => {
		expect(steps({ workers: 1 })).toEqual(["create", "workers", "review", "fix", "integrate"]);
		expect(scenesFor({ workers: 1 }).every((scene) => scene.plan.nodes.length === 1)).toBe(true);
	});

	it("leaves the parts for the person while joining is off", () => {
		const join = scenesFor({ join: false }).filter((scene) => scene.step === "join");
		expect(join).toHaveLength(1);
		expect(join[0].plan.nodes[0].state).toBe("ready_to_integrate");
		expect(scenesFor({}).filter((scene) => scene.step === "join").at(-1)!.plan.nodes[0].state).toBe("integrated");
	});

	it("waits for the person to ask for the review while it is not automatic", () => {
		const asked = scenesFor({ autoReview: false }).find((scene) => scene.step === "review")!;
		expect(asked.plan.finalReview?.status).toBe("no_pr");
		expect(asked.plan.orchestratorWaiting).toBe(true);
		expect(scenesFor({}).find((scene) => scene.step === "review")!.plan.finalReview?.status).toBe("reviewing");
	});

	it("carries the round limit and who integrates to the real cards", () => {
		const scene = scenesFor({ rounds: 0, autoMerge: true }).find((s) => s.step === "fix")!;
		expect(scene.plan.finalReview).toMatchObject({ correctionRound: 1, correctionLimit: 0 });
		expect(scene.plan.autoMerge).toBe(true);
	});
});

describe("preview layout", () => {
	const layoutOf = (workers: number, index: number) => {
		const plan = scenesFor({ workers })[index].plan;
		const parts = previewParts(workers);
		const graph = buildWorkflowGraph(plan, "horizontal");
		return { graph, layout: layoutWorkflow(graph, {}, "horizontal", { parts }) };
	};

	it.each([
		[1, 1],
		[3, 1],
		[5, 1],
		[10, 2],
		[20, 4],
		[0, 3],
	])("puts %i workers in %i columns of at most five", (workers, columns) => {
		const { graph, layout } = layoutOf(workers, 1);
		const xs = graph.nodes.filter((n) => n.type === "worker").map((n) => layout.positions[n.id].x);
		expect(new Set(xs).size).toBe(columns);
		for (const x of new Set(xs)) expect(xs.filter((other) => other === x).length).toBeLessThanOrEqual(5);
	});

	it.each([1, 3, 5, 10, 20, 0])("keeps the same frame in every step with %i workers", (workers) => {
		const bounds = scenesFor({ workers }).map((_, index) => layoutOf(workers, index).layout.bounds);
		for (const other of bounds) expect(other).toEqual(bounds[0]);
		const { graph, layout } = layoutOf(workers, scenesFor({ workers }).findIndex((s) => s.step === "fix"));
		for (const node of graph.nodes) {
			const { x, y } = layout.positions[node.id];
			expect(x).toBeGreaterThanOrEqual(0);
			expect(y).toBeGreaterThanOrEqual(0);
			if (node.type === "worker") expect(y + PREVIEW_WORKER_SLOT / 2).toBeLessThanOrEqual(layout.bounds.height);
		}
	});

	it("routes lines to farther columns through a row gap", () => {
		const { graph, layout } = layoutOf(10, 1);
		const workers = graph.nodes.filter((n) => n.type === "worker");
		expect(layout.lanes![workers[0].id]).toMatchObject({ in: undefined });
		expect(layout.lanes![workers[0].id].out).toBeDefined();
		const far = layout.lanes![workers[9].id];
		expect(far.out).toBeUndefined();
		expect(far.in!.y).toBeLessThan(layout.positions[workers[9].id].y);
	});
});
