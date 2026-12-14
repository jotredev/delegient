import type { components } from "../../api/schema";

export type AgentToolCapabilities = components["schemas"]["AgentToolCapabilities"];
export type ToolSupportStatus = AgentToolCapabilities["status"];
/** How a session runs: a chat (ACP or app-server driver) or the terminal UI. `undefined` when it is not known. */
export type ToolSessionMode = "chat" | "tui" | undefined;

/** Query keys of the capability reads; they live here (not in `workflow-panel-queries`) so they stay cheap to import. */
export const AGENT_TOOL_CAPABILITIES_KEY = ["agent-tool-capabilities"] as const;
export const sessionModeKey = (sessionId: string) => ["workflow-panel", "session-mode", sessionId] as const;

/** The pieces of tool data a panel can show, each one reported (or not) by the agent. */
export type ToolTopic = "commands" | "mcp" | "mcpUsage" | "files" | "skills" | "servers" | "exitCodes" | "timing";

export type TopicSupport = {
	/** False only when the daemon says this agent does not give that data. Unknown counts as reported (the panel behaves as before). */
	reported: boolean;
	status: ToolSupportStatus;
	/** The daemon's own reason, in English: why it is missing, or empty. For a tooltip or a log, never for the main text. */
	reason: string;
};

export type AgentToolSupport = {
	/** True once the capabilities of this agent are known; false while loading, on a failed read or for an agent the daemon does not list. */
	known: boolean;
	topics: Record<ToolTopic, TopicSupport>;
	/** True when the agent reports none of commands, MCP calls, files or skills. */
	reportsNothing: boolean;
};

const TOPICS: readonly ToolTopic[] = ["commands", "mcp", "mcpUsage", "files", "skills", "servers", "exitCodes", "timing"];
const REPORTED: TopicSupport = { reported: true, status: "provided", reason: "" };

/** What the panel assumes when it cannot tell: everything is reported, so nothing changes from how it was. */
export const UNKNOWN_TOOL_SUPPORT: AgentToolSupport = {
	known: false,
	topics: Object.fromEntries(TOPICS.map((topic) => [topic, REPORTED])) as Record<ToolTopic, TopicSupport>,
	reportsNothing: false,
};

const ALL_SOURCES = ["hook", "transcript", "chat"] as const;

/** The field of the tool-event contract that carries each topic. Servers come from the commands the agent ran. */
const TOPIC_FIELD: Record<Exclude<ToolTopic, "skills">, string> = {
	commands: "command",
	servers: "command",
	mcp: "mcp",
	mcpUsage: "response_bytes",
	files: "file_paths",
	exitCodes: "exit_code",
	timing: "started_at",
};

const rank = (status: ToolSupportStatus) => (status === "not_yet" ? 1 : 0);

/**
 * Which tool data an agent reports for a session. The session's mode picks the source: a chat session
 * is read through the chat driver, a terminal one through hooks and the transcript; an unknown mode
 * accepts any source. With no capabilities the answer is «all reported» (see `UNKNOWN_TOOL_SUPPORT`).
 */
export function toolSupportFor(capabilities: AgentToolCapabilities | undefined, mode: ToolSessionMode): AgentToolSupport {
	if (!capabilities) return UNKNOWN_TOOL_SUPPORT;
	const wanted = mode === "chat" ? ["chat"] : mode === "tui" ? ["hook", "transcript"] : ALL_SOURCES;
	const sources = capabilities.sources.filter((source) => (wanted as readonly string[]).includes(source.source));
	if (!sources.some((source) => source.status === "provided")) {
		// No source of this mode gives anything: say the best of their statuses and the reason of that source.
		const best = [...sources].sort((a, b) => rank(b.status) - rank(a.status))[0];
		const miss: TopicSupport = {
			reported: false,
			status: best?.status ?? capabilities.status,
			reason: best?.reason ?? "",
		};
		return { known: true, topics: Object.fromEntries(TOPICS.map((topic) => [topic, miss])) as Record<ToolTopic, TopicSupport>, reportsNothing: true };
	}
	const field = (name: string) => capabilities.fields.find((candidate) => candidate.field === name);
	const topics = {} as Record<ToolTopic, TopicSupport>;
	for (const topic of TOPICS) {
		if (topic === "skills" || (topic === "mcp" && field("mcp")?.status === "provided")) {
			// A kind counts only when a source of this session's mode records it: an ACP chat, for one, does not tell MCP calls or skills apart.
			const kind = topic === "skills" ? "skill" : "mcp";
			const recorded = sources.some((source) => source.status === "provided" && source.kinds.includes(kind));
			topics[topic] = recorded ? REPORTED : { reported: false, status: "not_available", reason: "" };
			continue;
		}
		const entry = field(TOPIC_FIELD[topic]);
		topics[topic] = entry?.status === "provided" ? REPORTED : { reported: false, status: entry?.status ?? "not_available", reason: entry?.reason ?? "" };
	}
	const reportsNothing = !(topics.commands.reported || topics.mcp.reported || topics.files.reported || topics.skills.reported);
	return { known: true, topics, reportsNothing };
}
