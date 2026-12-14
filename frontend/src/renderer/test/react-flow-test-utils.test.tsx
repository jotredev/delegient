import { ReactFlow, ReactFlowProvider } from "@xyflow/react";
import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { installReactFlowDomMocks } from "./react-flow-test-utils";

describe("react-flow test utils", () => {
	it("renders two React Flow nodes in jsdom", () => {
		installReactFlowDomMocks();
		render(
			<div style={{ width: 800, height: 600 }}>
				<ReactFlowProvider>
					<ReactFlow
						nodes={[
							{ id: "a", position: { x: 0, y: 0 }, data: { label: "Node A" } },
							{ id: "b", position: { x: 200, y: 0 }, data: { label: "Node B" } },
						]}
						edges={[]}
					/>
				</ReactFlowProvider>
			</div>,
		);
		expect(screen.getByText("Node A")).toBeInTheDocument();
		expect(screen.getByText("Node B")).toBeInTheDocument();
	});
});
