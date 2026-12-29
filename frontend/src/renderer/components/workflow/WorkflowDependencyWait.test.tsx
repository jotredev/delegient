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
	const button = (number: number) => screen.getByRole("button", { name: new RegExp(`Open #${number} `) });

	it("shows a wrapping row of numbered chips, with no bar", () => {
		const { container } = render(ui(three));
		expect(screen.getByText("Waits for")).toBeInTheDocument();
		const row = container.querySelector("[data-workflow-wait='waiting']")!;
		expect(row).toHaveClass("flex-wrap", "min-w-0");
		expect(row).toHaveTextContent("Waits for#41#42#43");
		expect(button(41)).toHaveClass("max-w-full");
		expect(container.querySelector("[data-workflow-wait-bar]")).toBeNull();
	});

	it("colours ready green, in progress blue, a problem amber and not started muted", () => {
		render(
			ui([
				chip(41, "integrated", true),
				chip(42, "working"),
				chip(43, "waiting_human"),
				chip(44, "in_review", false, "Review failed"),
				chip(45, "queued"),
				chip(46, "ready_to_integrate"),
			]),
		);
		expect([41, 42, 43, 44, 45, 46].map((n) => button(n).dataset.tone)).toEqual(["ready", "working", "needs-you", "needs-you", "idle", "ready"]);
	});

	it("a pending chip's tooltip name says the state its worker card prints", () => {
		render(ui([chip(44, "in_review", false, "Awaiting review")]));
		expect(button(44)).toHaveAccessibleName("Open #44 · not integrated yet: Awaiting review");
	});

	it("all integrated reads «Started after» with just the numbers", () => {
		const { container } = render(ui([chip(8, "integrated", true)]));
		expect(container.querySelector("[data-workflow-wait='started']")).toHaveTextContent(/^Started after#8$/);
		expect(container.querySelector("[data-workflow-wait='started'] svg")).toBeNull();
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
		expect(screen.getByRole("button", { name: "Open #42 · not integrated yet: Working" })).toBeInTheDocument();
	});
});
