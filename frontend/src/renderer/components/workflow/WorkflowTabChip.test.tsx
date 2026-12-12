import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { WorkflowTabChip } from "./WorkflowTabChip";

describe("WorkflowTabChip", () => {
	it("renders the translated label and selected state", () => {
		const { rerender } = render(<WorkflowTabChip active issueNumber={40} onActivate={vi.fn()} />);
		const tab = screen.getByRole("tab", { name: "Workflow of issue #40" });
		expect(tab).toHaveTextContent("Workflow");
		expect(tab).toHaveAttribute("aria-selected", "true");
		rerender(<WorkflowTabChip active={false} issueNumber={40} onActivate={vi.fn()} />);
		expect(screen.getByRole("tab")).toHaveAttribute("aria-selected", "false");
	});

	it("has no close button", () => {
		render(<WorkflowTabChip active issueNumber={40} onActivate={vi.fn()} />);
		expect(screen.queryByRole("button")).toBeNull();
	});

	it("calls onActivate", () => {
		const onActivate = vi.fn();
		render(<WorkflowTabChip active={false} issueNumber={40} onActivate={onActivate} />);
		fireEvent.click(screen.getByRole("tab"));
		expect(onActivate).toHaveBeenCalledTimes(1);
	});
});
