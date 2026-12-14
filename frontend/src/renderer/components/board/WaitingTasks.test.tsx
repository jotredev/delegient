import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { WaitingTasks } from "./WaitingTasks";
import type { QueuedSpawn } from "../../lib/spawn-response";

const entry = (over: Partial<QueuedSpawn>): QueuedSpawn => ({
	id: 7, projectId: "p1", reason: "capacity", waitingOn: [], position: 1, createdAt: "2026-12-14T09:00:00Z", active: 5, limit: 5, ...over,
});

describe("WaitingTasks", () => {
	it("lists each waiting task with why it waits and removes one", async () => {
		const onRemove = vi.fn();
		render(<WaitingTasks entries={[
			entry({ id: 7, issueNumber: 12, displayName: "Panels" }),
			entry({ id: 8, displayName: "Docs pass", reason: "dependencies", waitingOn: [4, 5], position: 2 }),
		]} onRemove={onRemove} />);
		expect(screen.getByRole("heading", { name: "Waiting" })).toBeInTheDocument();
		const rows = screen.getAllByRole("listitem");
		expect(rows).toHaveLength(2);
		expect(rows[0]).toHaveTextContent("#12");
		expect(rows[0]).toHaveTextContent("Panels");
		expect(rows[0]).toHaveTextContent("No free place");
		expect(rows[1]).toHaveTextContent("Docs pass");
		expect(rows[1]).toHaveTextContent("Waiting for #4, #5");
		await userEvent.click(screen.getAllByRole("button", { name: "Remove from queue" })[1]!);
		expect(onRemove).toHaveBeenCalledWith(8);
	});

	it("renders nothing without waiting tasks", () => {
		const { container } = render(<WaitingTasks entries={[]} onRemove={() => undefined} />);
		expect(container).toBeEmptyDOMElement();
	});
});
