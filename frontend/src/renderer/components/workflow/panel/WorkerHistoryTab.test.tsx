import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { workflowDemoPlan } from "../../../dev/workflow-demo-fixture";
import { demoEvents, demoSegments, demoServers, demoToolCapabilities, demoWorkerPrs } from "../../../dev/workflow-demo-panels";
import { TooltipProvider } from "../../ui/tooltip";

const { events, segments, servers, prs, capabilities, mode } = vi.hoisted(() => ({ events: vi.fn(), segments: vi.fn(), servers: vi.fn(), prs: vi.fn(), capabilities: vi.fn(), mode: vi.fn() }));
vi.mock("../../../lib/workflow-panel-queries", () => ({
	SESSION_EVENTS_LIMIT: 500,
	fetchSessionEvents: events,
	fetchWorkflowSegments: segments,
	fetchSessionServers: servers,
	fetchWorkerPrs: prs,
	fetchAgentToolCapabilities: capabilities,
	fetchSessionMode: mode,
	workflowPanelKeys: {
		events: (id: string) => ["ev", id],
		time: (id: string) => ["tm", id],
		servers: (id: string) => ["sv", id],
		scm: (id: string) => ["scm", id],
	},
}));

import { WorkerHistoryTab } from "./WorkerHistoryTab";

const plan = workflowDemoPlan("midflight", "orch");
const nodeOf = (n: number) => plan.nodes.find((node) => node.subIssue.number === n) as (typeof plan.nodes)[number];

function show(n: number) {
	return render(
		<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
			<TooltipProvider>
				<WorkerHistoryTab node={nodeOf(n)} plan={plan} />
			</TooltipProvider>
		</QueryClientProvider>,
	);
}

const titles = () => screen.getAllByTestId("history-event").map((row) => row.querySelector("p")?.textContent?.replace(/^\$ /, "") ?? "");

beforeEach(() => {
	vi.clearAllMocks();
	events.mockImplementation(async (id: string) => demoEvents("midflight", id, Date.now()));
	segments.mockImplementation(async (_plan: string, node: string) => demoSegments("midflight", node, Date.now()));
	servers.mockImplementation(async (id: string) => demoServers("midflight", id, Date.now()));
	prs.mockImplementation(async (id: string) => demoWorkerPrs("midflight", id, Date.now()));
	capabilities.mockImplementation(async () => demoToolCapabilities());
	mode.mockResolvedValue("tui");
});

describe("WorkerHistoryTab", () => {
	it("merges every source of the story oldest first (#43)", async () => {
		show(43);
		await screen.findAllByTestId("history-event");
		const list = titles();
		expect(list[0]).toBe("It entered the orchestrator's plan");
		expect(list.indexOf("It received Delegient's rules")).toBeLessThan(list.indexOf("It received its instructions"));
		expect(list.indexOf("It received its instructions")).toBeLessThan(list.indexOf("superpowers:test-driven-development"));
		expect(list.indexOf("superpowers:test-driven-development")).toBeLessThan(list.indexOf("Añadir el margen de renovación y NeedsRefresh"));
		expect(list.indexOf("Añadir el margen de renovación y NeedsRefresh")).toBeLessThan(list.indexOf("Opened PR #58"));
		expect(list.indexOf("Opened PR #58")).toBeLessThan(list.indexOf("Reviewer · Codex requested changes (round 1)"));
		expect(list.indexOf("Reviewer · Codex requested changes (round 1)")).toBeLessThan(list.indexOf("It received a correction"));
		expect(new Set(list).size).toBeLessThan(list.length + 1);
	});

	it("shows the commits, review round, PR and CI changes of a merged worker (#41)", async () => {
		show(41);
		await screen.findAllByTestId("history-event");
		const rows = screen.getAllByTestId("history-event");
		const types = new Set(rows.map((row) => row.getAttribute("data-event-type")));
		for (const type of ["plan", "prompt", "skill", "mcp", "command", "edit", "read", "commit", "review", "ci", "integration"]) expect(types.has(type), type).toBe(true);
		expect(titles()).toContain("Reviewer · Codex approved (round 1)");
		expect(titles()).toContain("PR #56 was merged");
		expect(titles()).toContain("Añadir los endpoints de inicio y vuelta de OAuth");
	});

	it("shows a stopped segment as «Stopped» with the note that it does not count (#42)", async () => {
		show(42);
		await screen.findAllByTestId("history-event");
		const stopped = screen.getAllByTestId("history-event").find((row) => row.getAttribute("data-event-type") === "state" && row.textContent?.includes("Stopped"));
		expect(stopped).toBeDefined();
		expect(stopped).toHaveTextContent("Agents were stopped. This time does not count.");
	});

	it("shows servers coming on and going off, and a failed command with its code (#43)", async () => {
		show(43);
		await screen.findAllByTestId("history-event");
		expect(titles()).toEqual(expect.arrayContaining(["It started a server", "It stopped the server"]));
		const failed = screen.getAllByTestId("history-event").find((row) => row.textContent?.includes("go test") && row.textContent?.includes("Failed"));
		expect(failed).toHaveTextContent("Failed · exit 1");
	});

	it("always says what Delegient does not keep, and counts the events", async () => {
		show(43);
		await screen.findAllByTestId("history-event");
		expect(screen.getByTestId("history-partial")).toHaveTextContent("File reads and edits only show up from when Delegient started recording them");
		expect(screen.getByText(/· \d+ events/)).toBeInTheDocument();
	});

	it("shows only the plan entry of a worker that never started, asking for no session data (#44)", async () => {
		show(44);
		await screen.findAllByTestId("history-event");
		expect(titles()).toEqual(["It entered the orchestrator's plan"]);
		expect(events).not.toHaveBeenCalled();
		expect(servers).not.toHaveBeenCalled();
	});

	it("says there is no data yet when nothing happened, with the note still visible", async () => {
		segments.mockResolvedValue([]);
		servers.mockResolvedValue([]);
		prs.mockResolvedValue([]);
		events.mockResolvedValue({ currentFile: null, events: [], serverNow: new Date().toISOString() });
		show(43);
		expect(await screen.findByText("No data yet.")).toBeInTheDocument();
		expect(screen.getByTestId("history-partial")).toBeInTheDocument();
	});

	it("warns when the timeline was cut at the page limit", async () => {
		events.mockResolvedValue({
			currentFile: null,
			serverNow: new Date().toISOString(),
			events: Array.from({ length: 500 }, (_, i) => ({ at: new Date(Date.UTC(2026, 11, 9, 12, 0, 0) + i * 1000).toISOString(), id: `tool:${i}`, name: "Bash", command: `c${i}`, type: "command" as const })),
		});
		show(43);
		expect(await screen.findByText("There are earlier events that are not shown: these are the latest 500.")).toBeInTheDocument();
	});

	it("renders only the rows near the viewport once the list is long", async () => {
		events.mockResolvedValue({
			currentFile: null,
			serverNow: new Date().toISOString(),
			events: Array.from({ length: 300 }, (_, i) => ({ at: new Date(Date.UTC(2026, 11, 9, 12, 0, 0) + i * 1000).toISOString(), id: `tool:${i}`, name: "Bash", command: `c${i}`, type: "command" as const })),
		});
		show(43);
		const list = await screen.findByTestId("history-virtual");
		const rendered = within(list).getAllByTestId("history-event").length;
		expect(rendered).toBeGreaterThan(0);
		// jsdom has no layout, so rows measure 0 px and more fit than on screen; still far from all 300 (+ segments).
		expect(rendered).toBeLessThan(250);
	});

	it("does not virtualize a short list", async () => {
		show(43);
		await screen.findAllByTestId("history-event");
		expect(screen.queryByTestId("history-virtual")).not.toBeInTheDocument();
	});

	it("says it could not load the history when the read fails", async () => {
		events.mockRejectedValue(new Error("boom"));
		show(43);
		expect(await screen.findByText("Could not load the history.")).toBeInTheDocument();
	});

	describe("an agent that reports no tools", () => {
		const silent = () =>
			demoToolCapabilities().map((entry) => ({
				...entry,
				status: "not_yet" as const,
				sources: entry.sources.map((source) => ({ ...source, status: "not_yet" as const, reason: "no tool extractor yet" })),
				fields: entry.fields.map((field) => ({ field: field.field, status: "not_yet" as const, reason: "no tool extractor yet" })),
			}));

		it("says at the top that the history only shows what Delegient sees", async () => {
			capabilities.mockResolvedValue(silent());
			show(43);
			expect(await screen.findByTestId("history-not-reported")).toHaveTextContent("Claude Code does not report the tools it uses: this history only shows what Delegient sees (the plan, the PR, CI and reviews).");
			await screen.findAllByTestId("history-event");
		});

		it("says nothing when the agent reports its tools", async () => {
			show(43);
			await screen.findAllByTestId("history-event");
			expect(screen.queryByTestId("history-not-reported")).not.toBeInTheDocument();
		});

		it("says nothing when the capabilities cannot be read", async () => {
			capabilities.mockRejectedValue(new Error("404"));
			show(43);
			await screen.findAllByTestId("history-event");
			await vi.waitFor(() => expect(capabilities).toHaveBeenCalled());
			expect(screen.queryByTestId("history-not-reported")).not.toBeInTheDocument();
		});

		it("says nothing for a worker that never started (#44)", async () => {
			capabilities.mockResolvedValue(silent());
			show(44);
			await screen.findAllByTestId("history-event");
			expect(screen.queryByTestId("history-not-reported")).not.toBeInTheDocument();
		});
	});
});
