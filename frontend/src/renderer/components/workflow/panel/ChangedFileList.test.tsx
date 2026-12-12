import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, it } from "vitest";
import { TooltipProvider } from "../../ui/tooltip";
import { ChangedFileList } from "./ChangedFileList";

const files = [
	{ path: "backend/a.go", status: "added" as const, additions: 96, deletions: 0, binary: false, size: 1 },
	{ path: "backend/b.go", status: "modified" as const, additions: 14, deletions: 3, binary: false, size: 1 },
	{ path: "backend/old.go", status: "deleted" as const, additions: 0, deletions: 31, binary: false, size: 1 },
];

function Harness({ onPick }: { onPick?: (path: string) => void }) {
	const [selected, setSelected] = useState<string | null>("backend/a.go");
	return (
		<TooltipProvider>
			<ChangedFileList
				commentCounts={{ "backend/b.go": 2 }}
				files={files}
				onSelect={(path) => {
					setSelected(path);
					onPick?.(path);
				}}
				selectedPath={selected}
			/>
		</TooltipProvider>
	);
}

describe("ChangedFileList", () => {
	it("names every status in words and shows plus and minus per file", () => {
		render(<Harness />);
		const options = screen.getAllByRole("option");
		expect(options).toHaveLength(3);
		expect(options[0]).toHaveTextContent("Created");
		expect(options[0]).toHaveTextContent("+96");
		expect(options[1]).toHaveTextContent("Modified");
		expect(options[1]).toHaveTextContent("Comments: 2");
		expect(options[2]).toHaveTextContent("Deleted");
		expect(options[2]).toHaveTextContent("−31");
		expect(options[0]).toHaveAttribute("aria-selected", "true");
	});

	it("moves with the arrow keys, Home and End and selects what it lands on", async () => {
		const user = userEvent.setup();
		const picked: string[] = [];
		render(<Harness onPick={(path) => picked.push(path)} />);
		screen.getAllByRole("option")[0]?.focus();
		await user.keyboard("{ArrowDown}");
		await user.keyboard("{End}");
		await user.keyboard("{Home}");
		expect(picked).toEqual(["backend/b.go", "backend/old.go", "backend/a.go"]);
	});

	it("selects on click", async () => {
		const picked: string[] = [];
		render(<Harness onPick={(path) => picked.push(path)} />);
		await userEvent.setup().click(screen.getAllByRole("option")[2] as HTMLElement);
		expect(picked).toEqual(["backend/old.go"]);
		expect(screen.getAllByRole("option")[2]).toHaveAttribute("aria-selected", "true");
	});
});
