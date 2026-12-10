import { describe, expect, it } from "vitest";
import { demoToolCapabilities } from "../dev/workflow-demo-panels";
import { toolSupportFor, UNKNOWN_TOOL_SUPPORT, type AgentToolCapabilities } from "./agent-tool-support";

const [claude, codex] = demoToolCapabilities() as [AgentToolCapabilities, AgentToolCapabilities];

const FIELDS = ["id", "kind", "tool_name", "mcp", "command", "output_excerpt", "file_paths", "started_at", "ended_at", "status", "exit_code", "response_bytes", "subagent"] as const;
/** An agent that provides nothing, as the daemon declares most of them. */
const none = (status: "not_yet" | "not_available", reason: string): AgentToolCapabilities => ({
	agent: "gemini",
	group: "G4 single-event hooks",
	status,
	kinds: [],
	sources: [
		{ source: "hook", status, reason, kinds: [] },
		{ source: "transcript", status: "not_yet", reason: "no tool extractor", kinds: [] },
		{ source: "chat", status: "not_available", reason: "the harness has no chat driver", kinds: [] },
	],
	fields: FIELDS.map((field) => ({ field, status, reason })),
});
/** An ACP agent: terminal sources not yet, chat provides the fields but no MCP, no skill, no sizes. */
const acp: AgentToolCapabilities = {
	agent: "droid",
	group: "G7 transcript only",
	status: "provided",
	kinds: ["command", "read", "edit", "search", "web", "other"],
	sources: [
		{ source: "hook", status: "not_available", reason: "lifecycle hooks only", kinds: [] },
		{ source: "transcript", status: "not_yet", reason: "no tool extractor", kinds: [] },
		{ source: "chat", status: "provided", kinds: ["command", "read", "edit", "search", "web", "other"] },
	],
	fields: FIELDS.map((field) =>
		field === "mcp" || field === "response_bytes" || field === "subagent"
			? { field, status: "not_available" as const, reason: "ACP does not say it" }
			: { field, status: "provided" as const, source: "chat" as const },
	),
};

describe("toolSupportFor", () => {
	it("treats everything as reported when the capabilities are unknown", () => {
		expect(toolSupportFor(undefined, "tui")).toBe(UNKNOWN_TOOL_SUPPORT);
		expect(UNKNOWN_TOOL_SUPPORT.known).toBe(false);
		expect(Object.values(UNKNOWN_TOOL_SUPPORT.topics).every((topic) => topic.reported)).toBe(true);
		expect(UNKNOWN_TOOL_SUPPORT.reportsNothing).toBe(false);
	});

	it("provided: Claude Code reports every topic, skills included, in the terminal and in chat", () => {
		for (const mode of ["tui", "chat", undefined] as const) {
			const support = toolSupportFor(claude, mode);
			expect(support.known).toBe(true);
			expect(Object.values(support.topics).every((topic) => topic.reported), String(mode)).toBe(true);
			expect(support.reportsNothing).toBe(false);
		}
	});

	it("provided: Codex reports commands and MCP calls but not skills (its kinds do not name them)", () => {
		const support = toolSupportFor(codex, "tui");
		expect(support.topics.commands.reported).toBe(true);
		expect(support.topics.mcp.reported).toBe(true);
		expect(support.topics.skills).toMatchObject({ reported: false });
		expect(support.reportsNothing).toBe(false);
	});

	it("not_yet: nothing is reported and the reason of the best source comes along", () => {
		const support = toolSupportFor(none("not_yet", "only AfterTool is installed"), "tui");
		expect(support.reportsNothing).toBe(true);
		expect(support.topics.commands).toEqual({ reported: false, status: "not_yet", reason: "only AfterTool is installed" });
		expect(Object.values(support.topics).every((topic) => !topic.reported)).toBe(true);
	});

	it("not_available: nothing is reported", () => {
		const support = toolSupportFor(none("not_available", "no hooks"), undefined);
		expect(support.reportsNothing).toBe(true);
		expect(support.topics.skills.reported).toBe(false);
		expect(support.topics.commands.status).toBe("not_yet");
	});

	it("terminal vs chat: an agent whose only provided source is chat reports nothing in the terminal", () => {
		const terminal = toolSupportFor(acp, "tui");
		expect(terminal.reportsNothing).toBe(true);
		expect(terminal.topics.commands.reported).toBe(false);
		const chat = toolSupportFor(acp, "chat");
		expect(chat.topics.commands.reported).toBe(true);
		expect(chat.topics.files.reported).toBe(true);
		expect(chat.reportsNothing).toBe(false);
	});

	it("an ACP agent in chat reports no MCP, no response sizes and no skills (they are not told apart)", () => {
		const chat = toolSupportFor(acp, "chat");
		expect(chat.topics.mcp.reported).toBe(false);
		expect(chat.topics.mcpUsage.reported).toBe(false);
		expect(chat.topics.skills.reported).toBe(false);
	});

	it("skills and MCP calls follow the kinds of the session's own sources", () => {
		expect(toolSupportFor(claude, "chat").topics.skills.reported).toBe(true);
		expect(toolSupportFor(codex, "chat").topics.skills.reported).toBe(false);
		// The daemon says the agent records MCP calls, but only in the terminal: an ACP chat does not tell them apart.
		const terminalOnlyMcp = { ...acp, sources: acp.sources.map((s) => (s.source === "transcript" ? { ...s, status: "provided" as const, kinds: ["command", "mcp"] } : s)), fields: acp.fields.map((f) => (f.field === "mcp" ? { field: f.field, status: "provided" as const, source: "transcript" as const } : f)) };
		expect(toolSupportFor(terminalOnlyMcp, "tui").topics.mcp.reported).toBe(true);
		expect(toolSupportFor(terminalOnlyMcp, "chat").topics.mcp).toEqual({ reported: false, status: "not_available", reason: "" });
	});

	it("a single missing field is reported per topic, with the daemon's reason", () => {
		const partial = { ...claude, fields: claude.fields.map((f) => (f.field === "response_bytes" ? { field: f.field, status: "not_available" as const, reason: "MCP sizes are not exposed" } : f)) };
		const support = toolSupportFor(partial, "tui");
		expect(support.topics.mcpUsage).toEqual({ reported: false, status: "not_available", reason: "MCP sizes are not exposed" });
		expect(support.topics.mcp.reported).toBe(true);
		expect(support.reportsNothing).toBe(false);
	});
});
