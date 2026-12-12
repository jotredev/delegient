import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, it, vi } from "vitest";
import { TooltipProvider } from "../../ui/tooltip";
import { WorkerTabs } from "./WorkerTabs";
import type { WorkerTab } from "./worker-tabs";

const NAMES = ["Summary", "Changes", "Instructions", "Activity", "History", "Git", "Time", "Usage"];

function Harness({ onChange }: { onChange?: (tab: WorkerTab) => void }) {
	const [tab, setTab] = useState<WorkerTab>("summary");
	return (
		<TooltipProvider>
			<WorkerTabs
				onValueChange={(next) => {
					setTab(next);
					onChange?.(next);
				}}
				value={tab}
			/>
		</TooltipProvider>
	);
}

describe("WorkerTabs", () => {
	it("has eight named options in a group named after the worker detail", () => {
		render(<Harness />);
		expect(screen.getByRole("group", { name: "Worker detail" })).toBeInTheDocument();
		for (const name of NAMES) expect(screen.getByRole("radio", { name })).toBeInTheDocument();
		expect(screen.getAllByRole("radio")).toHaveLength(8);
		expect(screen.getByRole("radio", { name: "Summary" })).toHaveAttribute("aria-checked", "true");
	});

	it("reports the chosen tab on click and on the arrow keys", async () => {
		const user = userEvent.setup();
		const onChange = vi.fn();
		render(<Harness onChange={onChange} />);
		await user.click(screen.getByRole("radio", { name: "Time" }));
		expect(onChange).toHaveBeenLastCalledWith("time");
		await user.keyboard("{ArrowRight}{Enter}");
		expect(onChange).toHaveBeenLastCalledWith("usage");
		expect(screen.getByRole("radio", { name: "Usage" })).toHaveAttribute("aria-checked", "true");
	});

	it("names an icon-only tab in a tooltip when it takes keyboard focus", async () => {
		const user = userEvent.setup();
		render(<Harness />);
		await user.tab();
		await user.keyboard("{ArrowRight}");
		expect(await screen.findByRole("tooltip")).toHaveTextContent("Changes");
	});
});
