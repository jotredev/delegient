import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { workflowDemoPlan } from "../../../dev/workflow-demo-fixture";
import { demoDeliveredPrompts } from "../../../dev/workflow-demo-panels";
import { TooltipProvider } from "../../ui/tooltip";

const { prompts, first } = vi.hoisted(() => ({ prompts: vi.fn(), first: vi.fn() }));
vi.mock("../../../lib/workflow-panel-queries", () => ({
	fetchDeliveredPrompts: prompts,
	fetchFirstRequest: first,
	workflowPanelKeys: { prompts: (id: string) => ["pr", id], firstRequest: (id: string) => ["fr", id] },
}));

import { WorkerInstructionsTab } from "./WorkerInstructionsTab";

const plan = workflowDemoPlan("midflight", "orch");
const nodeOf = (n: number) => plan.nodes.find((node) => node.subIssue.number === n) as (typeof plan.nodes)[number];

function show(n: number) {
	return render(
		<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
			<TooltipProvider>
				<WorkerInstructionsTab node={nodeOf(n)} />
			</TooltipProvider>
		</QueryClientProvider>,
	);
}

beforeEach(() => {
	vi.clearAllMocks();
	prompts.mockImplementation(async (id: string) => demoDeliveredPrompts("midflight", id, Date.now()));
	first.mockResolvedValue(null);
});

describe("WorkerInstructionsTab", () => {
	it("shows the initial task, then the later corrections in order, each with who caused it", async () => {
		show(43);
		const sections = await screen.findAllByTestId("instruction-message");
		expect(sections).toHaveLength(3);
		expect(sections[0]).toHaveTextContent(/^Orchestrator → Worker · \S/);
		expect(sections[0]).toHaveTextContent("Keep the session alive");
		expect(sections[1]).toHaveTextContent(/^Orchestrator → Worker/);
		expect(sections[1]).toHaveTextContent("Store the token in the system keychain");
		expect(sections[2]).toHaveTextContent(/^You → Worker/);
		expect(sections[2]).toHaveTextContent("Also make sure signing out deletes the stored token.");
		expect(screen.getByRole("heading", { name: "Initial instructions" })).toBeInTheDocument();
		expect(screen.getByRole("heading", { name: "Later corrections" })).toBeInTheDocument();
	});

	it("keeps the exact text behind a disclosure and copies the rules and the task together", async () => {
		const user = userEvent.setup();
		show(43);
		await screen.findByRole("heading", { name: "Initial instructions" });
		expect(screen.queryByTestId("exact-text")).not.toBeInTheDocument();
		await user.click(screen.getByRole("button", { name: "Exact text it received" }));
		const exact = screen.getByTestId("exact-text");
		expect(within(exact).getByText("Delegient rules")).toBeInTheDocument();
		expect(within(exact).getByText("Task")).toBeInTheDocument();
		expect(exact).toHaveTextContent("Never write a secret to disk in plain text.");
		await user.click(screen.getByRole("button", { name: "Copy the text" }));
		const copied = await navigator.clipboard.readText();
		expect(copied).toContain("Never write a secret to disk in plain text.");
		expect(copied).toContain("# Sub-issue #43");
		expect(copied).not.toContain("Also make sure signing out");
	});

	it("claims nobody when the daemon does not know who sent it, and says the card is not stored", async () => {
		prompts.mockResolvedValue([{ createdAt: "2026-12-09T12:00:00Z", id: 1, origin: "", role: "task", text: "Do the thing" }]);
		show(43);
		const message = await screen.findByTestId("instruction-message");
		expect(message).toHaveTextContent(/^Instructions → Worker/);
		expect(screen.getByText("The per-section card is not stored yet: here is the text as is.")).toBeInTheDocument();
	});

	it("falls back to the session's first message, saying so, when no prompt was recorded", async () => {
		prompts.mockResolvedValue([]);
		first.mockResolvedValue({ text: "The first message", at: "2026-12-09T12:00:00Z" });
		show(41);
		expect(await screen.findByTestId("instruction-message")).toHaveTextContent("The first message");
		expect(screen.getByText("Delegient did not store the exact text of this session: here is its first message.")).toBeInTheDocument();
		expect(screen.queryByRole("heading", { name: "Later corrections" })).not.toBeInTheDocument();
	});

	it("says it has no instructions yet for a worker that has not been launched, without asking the daemon", async () => {
		show(44);
		expect(await screen.findByText("It has no instructions yet: the orchestrator writes them when it launches it.")).toBeInTheDocument();
		expect(prompts).not.toHaveBeenCalled();
	});

	it("says it has no instructions when nothing was recorded and there is no first message either", async () => {
		prompts.mockResolvedValue([]);
		show(42);
		expect(await screen.findByText("It has no instructions yet: the orchestrator writes them when it launches it.")).toBeInTheDocument();
	});

	it("says it could not load them when the read fails", async () => {
		prompts.mockRejectedValue(new Error("boom"));
		show(43);
		expect(await screen.findByText("Could not load the instructions.")).toBeInTheDocument();
	});
});
