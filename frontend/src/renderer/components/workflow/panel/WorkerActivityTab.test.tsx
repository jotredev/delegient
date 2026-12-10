import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { workflowDemoPlan } from "../../../dev/workflow-demo-fixture";
import { demoEvents, demoMcpUsage, demoServers, demoSkills, demoToolCalls, demoToolCapabilities } from "../../../dev/workflow-demo-panels";
import type { ToolCall } from "../../../lib/workflow-panel-model";
import { TooltipProvider } from "../../ui/tooltip";

const { calls, servers, skills, events, usage, capabilities, mode } = vi.hoisted(() => ({ calls: vi.fn(), servers: vi.fn(), skills: vi.fn(), events: vi.fn(), usage: vi.fn(), capabilities: vi.fn(), mode: vi.fn() }));
vi.mock("../../../lib/workflow-panel-queries", () => ({
	TOOL_CALLS_PAGE: 50,
	fetchToolCalls: calls,
	fetchSessionServers: servers,
	fetchSessionSkills: skills,
	fetchSessionEvents: events,
	fetchSessionMcpUsage: usage,
	fetchAgentToolCapabilities: capabilities,
	fetchSessionMode: mode,
	workflowPanelKeys: {
		toolCalls: (id: string, kind: string) => ["tc", id, kind],
		servers: (id: string) => ["sv", id],
		skills: (id: string) => ["sk", id],
		events: (id: string) => ["ev", id],
		mcpUsage: (id: string) => ["mu", id],
	},
}));

import { WorkerActivityTab } from "./WorkerActivityTab";

const plan = workflowDemoPlan("midflight", "orch");
const nodeOf = (n: number) => plan.nodes.find((node) => node.subIssue.number === n) as (typeof plan.nodes)[number];

function show(n: number) {
	return render(
		<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
			<TooltipProvider>
				<WorkerActivityTab node={nodeOf(n)} />
			</TooltipProvider>
		</QueryClientProvider>,
	);
}

beforeEach(() => {
	vi.clearAllMocks();
	calls.mockImplementation(async (id: string, kind: ToolCall["kind"], before?: string, limit = 50) => demoToolCalls("midflight", id, Date.now(), kind, before, limit));
	servers.mockImplementation(async (id: string) => demoServers("midflight", id, Date.now()));
	skills.mockImplementation(async () => demoSkills());
	events.mockImplementation(async (id: string) => demoEvents("midflight", id, Date.now()));
	usage.mockImplementation(async (id: string) => demoMcpUsage("midflight", id));
	capabilities.mockImplementation(async () => demoToolCapabilities());
	mode.mockResolvedValue("tui");
});
afterEach(() => vi.useRealTimers());

const openCommands = async () => {
	const user = userEvent.setup();
	await user.click(screen.getByRole("radio", { name: /^Commands it ran/ }));
	return user;
};

describe("WorkerActivityTab", () => {
	it("shows right now what a working agent is editing and running (#42)", async () => {
		show(42);
		const now = await screen.findByTestId("activity-now");
		expect(now).toHaveTextContent("Working");
		expect(await within(now).findByTestId("now-file")).toHaveTextContent("frontend/src/renderer/components/SignIn.tsx");
		expect(within(now).getByTestId("now-command")).toHaveTextContent("$ npm run frontend:typecheck");
		expect(within(now).getAllByTestId("elapsed").length).toBeGreaterThan(0);
		expect(within(now).getByText("Since", { selector: "dt" })).toBeInTheDocument();
	});

	it("says a worker that is not working does nothing right now, and shows no running clock (#41)", async () => {
		show(41);
		const now = await screen.findByTestId("activity-now");
		expect(within(now).getByText("It is doing nothing right now.")).toBeInTheDocument();
		expect(within(now).queryByTestId("elapsed")).not.toBeInTheDocument();
	});

	it("ticks the elapsed clock every second", async () => {
		vi.useFakeTimers({ shouldAdvanceTime: true });
		show(42);
		const clock = (await screen.findAllByTestId("elapsed"))[0] as HTMLElement;
		const before = clock.textContent;
		await act(async () => void vi.advanceTimersByTime(65_000));
		expect(clock.textContent).not.toBe(before);
	});

	it("lists the skills by name only, and MCPs by server with how often", async () => {
		show(43);
		const skillRows = await screen.findAllByTestId("skill-row");
		expect(skillRows).toHaveLength(1);
		expect(skillRows[0]).toHaveTextContent("superpowers:test-driven-development");
		expect(skillRows[0]).not.toHaveTextContent("Use when implementing any feature or bugfix");
		expect(skillRows[0]).not.toHaveTextContent(/\d{2}:\d{2}/);
		const mcp = (await screen.findAllByTestId("mcp-row")).find((row) => row.textContent?.includes("context7")) as HTMLElement;
		expect(mcp).toHaveTextContent("context7");
		expect(mcp).toHaveTextContent("3 uses");
		expect(mcp).toHaveTextContent("zalando/go-keyring: guardar un secreto en el llavero");
		expect(mcp).toHaveTextContent("resolve-library-id");
		expect(mcp).not.toHaveTextContent(/\d{2}:\d{2}/);
	});

	it("does not invent a description for a skill the catalog does not know", async () => {
		skills.mockResolvedValue([{ displayName: "frontend-design", kind: "skill", name: "superpowers:test-driven-development" }]);
		show(43);
		const row = await screen.findByTestId("skill-row");
		expect(row).toHaveTextContent("superpowers:test-driven-development");
		expect(row.querySelector("p")).toBeNull();
	});

	it("shows servers on and off with their address and hours (#42 on, #43 off)", async () => {
		const first = show(42);
		const on = await screen.findByTestId("server-row");
		expect(on).toHaveTextContent("On");
		expect(on).toHaveTextContent("http://localhost:5173/");
		expect(on).toHaveTextContent(/since \d/);
		expect(on).toHaveTextContent("Time");
		first.unmount();
		show(43);
		const off = await screen.findByTestId("server-row");
		expect(off).toHaveTextContent("Off");
		expect(off).not.toHaveTextContent("since");
		expect(off).toHaveTextContent("→");
	});

	it("lists the commands oldest first with the failed one named, and the running and server ones marked (#42)", async () => {
		show(42);
		await screen.findByTestId("activity-now");
		await openCommands();
		const rows = await screen.findAllByTestId("command-row");
		expect(rows.map((row) => row.getAttribute("data-command-state"))).toEqual(["ok", "failed", "server", "running"]);
		expect(rows[1]).toHaveTextContent("Failed · exit 2");
		expect(rows[1]).toHaveTextContent("Checks that the TypeScript compiles with no errors");
		expect(rows[2]).toHaveTextContent("Server on");
		expect(rows[3]).toHaveTextContent("Running");
	});

	it("shows a server command whose server was shut down as «Server · off» (#43)", async () => {
		show(43);
		await screen.findByTestId("activity-now");
		await openCommands();
		const rows = await screen.findAllByTestId("command-row");
		expect(rows.map((row) => row.getAttribute("data-command-state"))).toEqual(["failed", "ok", "ok", "server", "ok", "running"]);
		expect(rows[3]).toHaveTextContent("Server · off");
	});

	it("counts the commands next to the sub-tab and always lists the three tool blocks (#41, #42)", async () => {
		show(41);
		await screen.findByTestId("activity-now");
		expect(await screen.findByTestId("command-count")).toHaveTextContent("3");
		expect(await screen.findByTestId("tools-list")).toHaveTextContent("None.");
	});

	it("shows the file being edited and the running command in #43, under one «Since»", async () => {
		show(43);
		const now = await screen.findByTestId("activity-now");
		expect(await within(now).findByTestId("now-file")).toHaveTextContent("backend/internal/auth/session_store.go");
		expect(within(now).getByTestId("now-command")).toHaveTextContent("$ go test ./internal/auth/... -run TestSessionStore");
	});

	it("puts the agent's own summary before the family line (#43)", async () => {
		show(43);
		await screen.findByTestId("activity-now");
		await openCommands();
		const rows = await screen.findAllByTestId("command-row");
		const tests = rows.filter((row) => row.textContent?.includes("go test ./internal/auth/...") && row.getAttribute("data-command-state") !== "running");
		expect(within(tests[0] as HTMLElement).getByTestId("command-what")).toHaveTextContent("Corre los tests del paquete de autenticación");
		expect(within(tests[1] as HTMLElement).getByTestId("command-what")).toHaveTextContent("Runs the Go tests");
	});

	it("shows the empty states of a worker that never started and asks the daemon for nothing (#44)", async () => {
		show(44);
		expect(await screen.findByText("It has not used any tool yet: it has not started.")).toBeInTheDocument();
		await openCommands();
		expect(screen.getByText("It has not run any command yet.")).toBeInTheDocument();
		expect(calls).not.toHaveBeenCalled();
		expect(events).not.toHaveBeenCalled();
	});

	it("asks for the tools only while that view is open", async () => {
		show(43);
		await screen.findAllByTestId("skill-row");
		expect(calls.mock.calls.map((c) => c[1]).sort()).toEqual(["command", "mcp", "skill"]);
		calls.mockClear();
		await openCommands();
		await screen.findAllByTestId("command-row");
		expect(calls).not.toHaveBeenCalled();
	});

	describe("what the agent does not report", () => {
		const empty = async (id: string, kind: string) => (kind === "command" || kind === "skill" || kind === "mcp" ? [] : demoToolCalls("midflight", id, Date.now(), kind as ToolCall["kind"], undefined, 50));
		/** Claude Code's declaration with some fields not available, as the daemon states them. */
		const without = (agent: string, ...missing: string[]) =>
			demoToolCapabilities().map((entry) =>
				entry.agent === agent ? { ...entry, fields: entry.fields.map((f) => (missing.includes(f.field) ? { field: f.field, status: "not_available" as const, reason: "no" } : f)) } : entry,
			);

		it("says Codex does not report skills instead of «None.», and still lists what it did report (#42)", async () => {
			show(42);
			expect(await screen.findByText("Codex does not report the skills it loads.")).toBeInTheDocument();
			expect(screen.getAllByTestId("mcp-row")).toHaveLength(1);
			expect(screen.queryByText("None.")).not.toBeInTheDocument();
		});

		it("keeps «None.» for an empty block of an agent that does report it (#43, Claude Code)", async () => {
			calls.mockImplementation(empty);
			servers.mockResolvedValue([]);
			show(43);
			await screen.findByTestId("tools-list");
			expect(await screen.findAllByText("None.")).toHaveLength(3);
			expect(screen.queryByText(/does not report/)).not.toBeInTheDocument();
		});

		it("says the agent does not report MCPs and servers when it reports neither commands nor MCP calls", async () => {
			capabilities.mockResolvedValue(without("claude-code", "mcp", "command"));
			calls.mockImplementation(empty);
			servers.mockResolvedValue([]);
			show(43);
			expect(await screen.findByText("Claude Code does not report the MCPs it uses.")).toBeInTheDocument();
			expect(screen.getByText("Claude Code does not report the servers it starts.")).toBeInTheDocument();
			// Skills are still reported, so only that block says «None.».
			expect(screen.getAllByText("None.")).toHaveLength(1);
		});

		it("says the commands are not reported when the list is empty and the agent gives none (#42)", async () => {
			capabilities.mockResolvedValue(without("codex", "command"));
			calls.mockImplementation(empty);
			show(42);
			await screen.findByTestId("activity-now");
			await openCommands();
			expect(await screen.findByText("Codex does not report the commands it runs.")).toBeInTheDocument();
			expect(screen.queryByText("It has not run any command yet.")).not.toBeInTheDocument();
		});

		it("still lists the commands it has when the agent is not declared to report them", async () => {
			capabilities.mockResolvedValue(without("codex", "command"));
			show(42);
			await screen.findByTestId("activity-now");
			await openCommands();
			expect(await screen.findAllByTestId("command-row")).toHaveLength(4);
			expect(screen.queryByText(/does not report the commands/)).not.toBeInTheDocument();
		});

		it("shows no MCP numbers when the agent gives no response sizes, and says why once (#43)", async () => {
			capabilities.mockResolvedValue(without("claude-code", "response_bytes"));
			show(43);
			await screen.findAllByTestId("mcp-row");
			expect(screen.queryByTestId("mcp-metrics")).not.toBeInTheDocument();
			expect(await screen.findAllByTestId("mcp-usage-not-reported")).toHaveLength(1);
		});

		it("shows the MCP numbers when the agent reports sizes (#43)", async () => {
			show(43);
			expect((await screen.findAllByTestId("mcp-metrics")).length).toBeGreaterThan(0);
			expect(screen.queryByTestId("mcp-usage-not-reported")).not.toBeInTheDocument();
		});

		it("behaves as before when the capabilities cannot be read", async () => {
			capabilities.mockRejectedValue(new Error("404"));
			calls.mockImplementation(empty);
			servers.mockResolvedValue([]);
			show(42);
			await screen.findByTestId("tools-list");
			await vi.waitFor(() => expect(capabilities).toHaveBeenCalled());
			expect(await screen.findAllByText("None.")).toHaveLength(3);
			expect(screen.queryByText(/does not report/)).not.toBeInTheDocument();
		});

		it("uses the chat source in a chat session: Codex's chat reports no skills either, an ACP agent no MCP", async () => {
			mode.mockResolvedValue("chat");
			capabilities.mockResolvedValue([
				{ agent: "codex", group: "G2 Codex", status: "provided", kinds: ["command", "mcp", "edit", "web", "subagent", "other"], sources: [{ source: "chat", status: "provided", kinds: ["command", "mcp", "edit", "web", "subagent", "other"] }], fields: demoToolCapabilities()[1]?.fields ?? [] },
			]);
			calls.mockImplementation(empty);
			servers.mockResolvedValue([]);
			show(42);
			expect(await screen.findByText("Codex does not report the skills it loads.")).toBeInTheDocument();
		});
	});

	describe("paging the commands", () => {
		const page = (count: number, startMinute: number): ToolCall[] =>
			Array.from({ length: count }, (_, i) => ({
				category: "", command: `cmd-${startMinute}-${i}`, durationMs: 1000, endedAt: "2026-12-09T12:00:00Z", exitCode: 0, failed: false,
				id: `p${startMinute}-${i}`, kind: "command" as const, mcpServer: "", name: "Bash", output: "", outputTruncated: false,
				startedAt: new Date(Date.UTC(2026, 11, 9, 12, 0, 0) - (startMinute + i) * 1000).toISOString(), summary: "",
			}));

		it("offers more only after a full page and asks for older ones from the oldest start", async () => {
			const first = page(50, 0);
			calls.mockImplementation(async (_id: string, kind: string, before?: string) => (kind !== "command" ? [] : before ? page(3, 100) : first));
			show(43);
			await screen.findByTestId("activity-now");
			const user = await openCommands();
			expect(await screen.findAllByTestId("command-row")).toHaveLength(50);
			await user.click(screen.getByRole("button", { name: "Show more" }));
			await vi.waitFor(() => expect(screen.getAllByTestId("command-row")).toHaveLength(53));
			expect(calls).toHaveBeenCalledWith("worker-43", "command", first[49]?.startedAt);
			expect(screen.queryByRole("button", { name: "Show more" })).not.toBeInTheDocument();
		});

		it("offers nothing more for a short page", async () => {
			calls.mockImplementation(async (_id: string, kind: string) => (kind === "command" ? page(10, 0) : []));
			show(43);
			await screen.findByTestId("activity-now");
			await openCommands();
			expect(await screen.findAllByTestId("command-row")).toHaveLength(10);
			expect(screen.queryByRole("button", { name: "Show more" })).not.toBeInTheDocument();
		});
	});

	it("says it could not load the activity when a read fails", async () => {
		calls.mockRejectedValue(new Error("boom"));
		show(43);
		expect(await screen.findByText("Could not load the activity.")).toBeInTheDocument();
	});

	describe("approximate MCP usage", () => {
		const rows = async () => {
			show(43);
			await screen.findAllByTestId("skill-row");
			await screen.findAllByTestId("mcp-metrics");
			return screen.getAllByTestId("mcp-row");
		};

		it("shows the split tokens and the cost of a measured MCP, labelled approximate", async () => {
			const row = (await rows()).find((r) => r.textContent?.includes("context7")) as HTMLElement;
			const metrics = await within(row).findByTestId("mcp-metrics");
			expect(within(metrics).getByTestId("mcp-metric-uncached")).toHaveTextContent("uncached1.9K");
			expect(within(metrics).getByTestId("mcp-metric-write")).toHaveTextContent("cache write500");
			expect(within(metrics).getByTestId("mcp-metric-read")).toHaveTextContent("cache reads7.2K");
			expect(within(metrics).getByTestId("mcp-metric-injected")).toHaveTextContent("2.4K");
			expect(within(metrics).getByTestId("mcp-metric-cost")).toHaveTextContent("$0.0015");
			expect(within(metrics).getByTestId("mcp-approx")).toHaveTextContent("approx.");
			expect(row).toHaveTextContent("3 uses");
		});

		it("hides what is absent: no cost for a size estimate and no cache figures it did not report", async () => {
			const row = (await rows()).find((r) => r.textContent?.includes("linear")) as HTMLElement;
			const metrics = await within(row).findByTestId("mcp-metrics");
			expect(within(metrics).queryByTestId("mcp-metric-cost")).not.toBeInTheDocument();
			expect(within(metrics).queryByTestId("mcp-metric-write")).not.toBeInTheDocument();
			expect(within(metrics).queryByTestId("mcp-metric-read")).not.toBeInTheDocument();
			expect(within(metrics).getByTestId("mcp-metric-uncached")).toHaveTextContent("10.5K");
		});

		it("explains per basis how the numbers were obtained", async () => {
			const user = userEvent.setup();
			const all = await rows();
			const approx = async (name: string) => {
				const row = all.find((r) => r.textContent?.includes(name)) as HTMLElement;
				await user.hover(await within(row).findByTestId("mcp-approx"));
				const tip = (await screen.findAllByText(/^Approximate\./)).at(-1) as HTMLElement;
				await user.unhover(within(row).getByTestId("mcp-approx"));
				return tip.textContent;
			};
			expect(await approx("context7")).toMatch(/Measured as how much the model's input grew/);
		});

		it("explains the size estimate and the mixed basis", async () => {
			usage.mockResolvedValue([
				{ approximate: true, basis: "size_estimate", injectedTokens: 10, server: "linear", uses: 1 },
				{ approximate: true, basis: "mixed", injectedTokens: 20, server: "context7", uses: 3 },
			]);
			const user = userEvent.setup();
			const all = await rows();
			await user.hover(await within(all[0] as HTMLElement).findByTestId("mcp-approx"));
			expect((await screen.findAllByText(/Estimated from the size of this MCP's responses/)).length).toBeGreaterThan(0);
			await user.hover(within(all[1] as HTMLElement).getByTestId("mcp-approx"));
			expect((await screen.findAllByText(/for others it was estimated from the response size/)).length).toBeGreaterThan(0);
		});

		it("follows the API order, busiest first, and keeps unlisted servers after", async () => {
			usage.mockResolvedValue([
				{ approximate: true, server: "linear", uses: 1 },
				{ approximate: true, server: "context7", uses: 3 },
			]);
			show(43);
			await screen.findAllByTestId("skill-row");
			await vi.waitFor(() => expect(screen.getAllByTestId("mcp-row")[0]).toHaveTextContent("linear"));
			expect(screen.getAllByTestId("mcp-row")[1]).toHaveTextContent("context7");
		});

		it("shows a server with only its uses and no metrics line (#42)", async () => {
			show(42);
			const row = await screen.findByTestId("mcp-row");
			expect(row).toHaveTextContent("2 uses");
			expect(within(row).queryByTestId("mcp-metrics")).not.toBeInTheDocument();
		});

		it("keeps the rows when the usage read fails", async () => {
			usage.mockRejectedValue(new Error("boom"));
			show(43);
			expect(await screen.findAllByTestId("mcp-row")).toHaveLength(2);
			await vi.waitFor(() => expect(usage).toHaveBeenCalled());
			expect(screen.queryByTestId("mcp-metrics")).not.toBeInTheDocument();
		});
	});
});
