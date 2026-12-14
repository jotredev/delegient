import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { WorkerLimitDialog } from "./WorkerLimitDialog";

describe("WorkerLimitDialog", () => {
	it("offers to queue the task or start it anyway", async () => {
		const onQueue = vi.fn();
		const onStart = vi.fn();
		render(<WorkerLimitDialog open active={5} limit={5} canQueue onQueue={onQueue} onStart={onStart} onCancel={() => undefined} />);
		expect(screen.getByRole("dialog", { name: "Worker limit reached" })).toHaveTextContent("5 of 5 workers are running in this project.");
		await userEvent.click(screen.getByRole("button", { name: "Queue it" }));
		expect(onQueue).toHaveBeenCalledTimes(1);
		await userEvent.click(screen.getByRole("button", { name: "Start anyway" }));
		expect(onStart).toHaveBeenCalledTimes(1);
	});

	it("says why a task with files cannot wait in the queue", () => {
		render(<WorkerLimitDialog open active={3} limit={3} canQueue={false} onQueue={() => undefined} onStart={() => undefined} onCancel={() => undefined} />);
		expect(screen.getByRole("button", { name: "Queue it" })).toBeDisabled();
		expect(screen.getByText("A task with attached files can't wait in the queue.")).toBeInTheDocument();
	});
});
