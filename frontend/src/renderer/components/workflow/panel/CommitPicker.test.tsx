import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, it, vi } from "vitest";
import { demoChanges } from "../../../dev/workflow-demo-panels";
import type { ChangesSelection } from "../../../lib/workflow-panel-model";
import { TooltipProvider } from "../../ui/tooltip";
import { CommitPicker } from "./CommitPicker";

const data = demoChanges("midflight", "worker-43", Date.now());

function Harness({ onChange, initial = { kind: "all" } as ChangesSelection, picked = data }: { onChange?: (s: ChangesSelection) => void; initial?: ChangesSelection; picked?: typeof data }) {
	const [value, setValue] = useState<ChangesSelection>(initial);
	return (
		<TooltipProvider>
			<CommitPicker data={picked} onChange={(next) => { setValue(next); onChange?.(next); }} value={value} />
		</TooltipProvider>
	);
}

describe("CommitPicker", () => {
	it("says all changes and the commit count on its button", () => {
		render(<Harness />);
		expect(screen.getByRole("button", { name: "Choose which changes to see" })).toHaveTextContent("All changes · Commits: 3");
	});

	it("lists all changes, each commit with its short sha and subject, and the uncommitted work", async () => {
		const user = userEvent.setup();
		render(<Harness />);
		await user.click(screen.getByRole("button", { name: "Choose which changes to see" }));
		const items = screen.getAllByRole("menuitemradio");
		expect(items).toHaveLength(5);
		expect(items[0]).toHaveTextContent("All changes");
		expect(items[1]).toHaveTextContent("e4d2b8a");
		expect(items[1]).toHaveTextContent("Renovar el token antes de que caduque");
		expect(items[4]).toHaveTextContent("Uncommitted");
		expect(within(items[4] as HTMLElement).getByText(/Files: 2/)).toBeInTheDocument();
	});

	it("reports the chosen commit and shows it on the button", async () => {
		const user = userEvent.setup();
		const onChange = vi.fn();
		render(<Harness onChange={onChange} />);
		await user.click(screen.getByRole("button", { name: "Choose which changes to see" }));
		await user.click(screen.getAllByRole("menuitemradio")[2] as HTMLElement);
		expect(onChange).toHaveBeenCalledWith({ kind: "commit", sha: "c90a4f2b17e68d3a05c4b9e2f8d1a7630b5e9c14" });
		expect(screen.getByRole("button", { name: "Choose which changes to see" })).toHaveTextContent("c90a4f2 Guardar la sesión en disco");
	});

	it("leaves out Uncommitted when there is no work in progress", async () => {
		const user = userEvent.setup();
		render(<Harness picked={demoChanges("midflight", "worker-41", Date.now())} />);
		await user.click(screen.getByRole("button", { name: "Choose which changes to see" }));
		expect(screen.getAllByRole("menuitemradio")).toHaveLength(3);
		expect(screen.queryByText("Uncommitted")).toBeNull();
	});
});
