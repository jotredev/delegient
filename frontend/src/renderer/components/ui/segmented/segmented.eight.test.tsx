import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, it } from "vitest";
import { TooltipProvider } from "../tooltip";
import { Segmented } from "./segmented";
import { SegmentedItem } from "./subcomponents/segmented-item";

const NAMES = ["Summary", "Changes", "Instructions", "Activity", "History", "Git", "Time", "Usage"];

function Eight({ width }: { width: number }) {
	const [value, setValue] = useState("Summary");
	return (
		<TooltipProvider>
			<div style={{ width }}>
				<Segmented aria-label="Worker detail" display="reveal" onValueChange={setValue} value={value}>
					{NAMES.map((name) => (
						<SegmentedItem key={name} startIcon={<svg aria-hidden="true" />} value={name}>
							{name}
						</SegmentedItem>
					))}
				</Segmented>
			</div>
		</TooltipProvider>
	);
}

describe("Segmented with eight options (worker panel)", () => {
	it("renders eight options, each with an accessible name, in one group", () => {
		render(<Eight width={448} />);
		expect(screen.getByRole("group", { name: "Worker detail" })).toBeInTheDocument();
		const radios = screen.getAllByRole("radio");
		expect(radios).toHaveLength(8);
		NAMES.forEach((name) => expect(screen.getByRole("radio", { name })).toBeInTheDocument());
		expect(screen.getByRole("radio", { name: "Summary" })).toHaveAttribute("aria-checked", "true");
	});

	it("moves the selection with the arrow keys, Home and End", async () => {
		const user = userEvent.setup();
		render(<Eight width={448} />);
		screen.getByRole("radio", { name: "Summary" }).focus();
		await user.keyboard("{ArrowRight}{Enter}");
		expect(screen.getByRole("radio", { name: "Changes" })).toHaveAttribute("aria-checked", "true");
		await user.keyboard("{End}{Enter}");
		expect(screen.getByRole("radio", { name: "Usage" })).toHaveAttribute("aria-checked", "true");
		await user.keyboard("{Home}{Enter}");
		expect(screen.getByRole("radio", { name: "Summary" })).toHaveAttribute("aria-checked", "true");
	});

	it("names an icon-only option in a tooltip on keyboard focus, also in a narrow row", async () => {
		const user = userEvent.setup();
		render(<Eight width={300} />);
		await user.tab();
		await user.keyboard("{ArrowRight}");
		expect(await screen.findByRole("tooltip")).toHaveTextContent("Changes");
		// The name stays reachable by assistive tech even when only the icon is visible.
		expect(screen.getByRole("radio", { name: "History" })).toBeInTheDocument();
	});
});
