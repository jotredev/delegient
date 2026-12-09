import { fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

const { rf, viewport, reduced } = vi.hoisted(() => ({
	rf: { zoomIn: vi.fn(), zoomOut: vi.fn(), fitView: vi.fn() },
	viewport: { zoom: 1 },
	reduced: { value: false },
}));
vi.mock("@xyflow/react", async (importOriginal) => ({
	...(await importOriginal<typeof import("@xyflow/react")>()),
	useReactFlow: () => rf,
	useViewport: () => ({ x: 0, y: 0, zoom: viewport.zoom }),
	Panel: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
}));
vi.mock("motion/react", async (importOriginal) => ({
	...(await importOriginal<typeof import("motion/react")>()),
	useReducedMotion: () => reduced.value,
}));

import { TooltipProvider } from "../ui/tooltip";
import { WorkflowControls } from "./WorkflowControls";

const ui = (orientation: "horizontal" | "vertical" = "horizontal") => (
	<TooltipProvider>
		<WorkflowControls orientation={orientation} />
	</TooltipProvider>
);

beforeEach(() => {
	rf.zoomIn.mockReset();
	rf.zoomOut.mockReset();
	rf.fitView.mockReset();
	viewport.zoom = 1;
	reduced.value = false;
});

describe("WorkflowControls", () => {
	it("renders three named buttons in a labelled group", () => {
		render(ui());
		const group = screen.getByRole("group", { name: "Map controls" });
		expect(group).toBeInTheDocument();
		for (const name of ["Zoom in", "Zoom out", "Fit to view"]) {
			expect(screen.getByRole("button", { name })).toBeInTheDocument();
		}
	});

	it("shows a tooltip on hover", async () => {
		render(ui());
		await userEvent.hover(screen.getByRole("button", { name: "Zoom in" }));
		expect(await screen.findByRole("tooltip")).toHaveTextContent("Zoom in");
	});

	it("zoom in and out call the React Flow instance", () => {
		render(ui());
		fireEvent.click(screen.getByRole("button", { name: "Zoom in" }));
		fireEvent.click(screen.getByRole("button", { name: "Zoom out" }));
		expect(rf.zoomIn).toHaveBeenCalledTimes(1);
		expect(rf.zoomOut).toHaveBeenCalledTimes(1);
	});

	it("fit respects the readable minimum for the orientation", () => {
		const { rerender } = render(ui("horizontal"));
		fireEvent.click(screen.getByRole("button", { name: "Fit to view" }));
		expect(rf.fitView).toHaveBeenLastCalledWith(expect.objectContaining({ minZoom: 0.8, maxZoom: 1, duration: 150 }));
		rerender(ui("vertical"));
		fireEvent.click(screen.getByRole("button", { name: "Fit to view" }));
		expect(rf.fitView).toHaveBeenLastCalledWith(expect.objectContaining({ minZoom: 0.6 }));
	});

	it("fit does not animate under reduced motion", () => {
		reduced.value = true;
		render(ui());
		fireEvent.click(screen.getByRole("button", { name: "Fit to view" }));
		expect(rf.fitView).toHaveBeenLastCalledWith(expect.objectContaining({ duration: 0 }));
	});

	it("buttons disable at the zoom limits", () => {
		viewport.zoom = 1.5;
		const { rerender } = render(ui());
		expect(screen.getByRole("button", { name: "Zoom in" })).toBeDisabled();
		expect(screen.getByRole("button", { name: "Zoom out" })).toBeEnabled();
		viewport.zoom = 0.4;
		rerender(ui());
		expect(screen.getByRole("button", { name: "Zoom out" })).toBeDisabled();
		expect(screen.getByRole("button", { name: "Zoom in" })).toBeEnabled();
	});

	it("controls are reachable by Tab in order", async () => {
		render(ui());
		await userEvent.tab();
		expect(screen.getByRole("button", { name: "Zoom in" })).toHaveFocus();
		await userEvent.tab();
		expect(screen.getByRole("button", { name: "Zoom out" })).toHaveFocus();
		await userEvent.tab();
		expect(screen.getByRole("button", { name: "Fit to view" })).toHaveFocus();
	});
});
