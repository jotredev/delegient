import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import type { WaitingChip } from "../../lib/workflow-graph";
import { TooltipProvider } from "../ui/tooltip";
import { WorkflowDependencyWait } from "./WorkflowDependencyWait";

const chip = (number: number, state: WaitingChip["state"], integrated = false, displayStatus = ""): WaitingChip => ({
	nodeId: `node-${number}`,
	mapId: `worker:node-${number}`,
	number,
	state,
	displayStatus,
	integrated,
});

const ui = (chips: WaitingChip[], onOpen = vi.fn()) => (
	<TooltipProvider>
		<div data-testid="card" onClick={() => onOpen("card")}>
			<WorkflowDependencyWait chips={chips} onOpen={onOpen} />
		</div>
	</TooltipProvider>
);

const three = [chip(41, "integrated", true), chip(42, "working"), chip(43, "fixing")];

describe("WorkflowDependencyWait", () => {
	it("shows 1 of 3 ready with a three-segment bar", () => {
		const { container } = render(ui(three));
		expect(screen.getByText("Waits for")).toBeInTheDocument();
		expect(screen.getByText("1 of 3 ready")).toBeInTheDocument();
		expect(container.querySelectorAll("[data-workflow-wait-bar] > i")).toHaveLength(3);
	});

	it("integrated chip shows the integrated word and pending chips their state", () => {
		render(ui(three));
		expect(screen.getByRole("button", { name: /Open #41/ })).toHaveTextContent("#41 integrated");
		expect(screen.getByRole("button", { name: /Open #42/ })).toHaveTextContent("#42 working");
		expect(screen.getByRole("button", { name: /Open #43/ })).toHaveTextContent("#43 fixing");
	});

	it("a chip prints the derived status its worker card prints, not the timing state", () => {
		render(ui([chip(44, "in_review", false, "Awaiting review")]));
		expect(screen.getByRole("button", { name: /Open #44/ })).toHaveTextContent("#44 awaiting review");
	});

	it("all integrated renders the started-after line", () => {
		const { container } = render(ui([chip(41, "integrated", true)]));
		expect(screen.getByText("Started after")).toBeInTheDocument();
		expect(container.querySelector("[data-workflow-wait='waiting']")).toBeNull();
	});

	it("no dependencies renders nothing", () => {
		const { container } = render(ui([]));
		expect(container.querySelector("[data-workflow-wait]")).toBeNull();
	});

	it("chip click opens that worker and does not open the card", () => {
		const onOpen = vi.fn();
		render(ui(three, onOpen));
		fireEvent.click(screen.getByRole("button", { name: /Open #42/ }));
		expect(onOpen).toHaveBeenCalledTimes(1);
		expect(onOpen).toHaveBeenCalledWith("worker:node-42");
	});

	it("chip is a real keyboard-reachable button with a tooltip name", () => {
		render(ui(three));
		const button = screen.getByRole("button", { name: "Open #41 · already integrated into the issue branch" });
		expect(button.tagName).toBe("BUTTON");
		expect(button).not.toHaveAttribute("tabindex", "-1");
		expect(screen.getByRole("button", { name: "Open #42 · not integrated yet" })).toBeInTheDocument();
	});
});
