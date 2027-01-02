import { describe, expect, it } from "vitest";
import { NODE_WIDTH } from "../../lib/workflow-layout";
import { handlesFor } from "./WorkflowNodeShell";

describe("handlesFor, left to right", () => {
	it.each(["issue", "worker", "final", "reviewer", "sync"] as const)("meets the %s card at its middle", (kind) => {
		// No offset: React Flow then places the handle halfway down, whatever the card's height.
		expect(handlesFor(kind, "horizontal").map((handle) => handle.style)).toEqual([undefined, undefined]);
	});

	it("meets the end circle at its centre, above its label", () => {
		expect(handlesFor("end", "horizontal")).toMatchObject([{ id: "in", style: { top: NODE_WIDTH.end / 2 } }]);
	});
});
