export type AgentSpec = { agent: string; model: string; effort: string };
/** What the project is configured to run for each role; used before a node reports its own. */
export type WorkflowAgentDefaults = { worker?: AgentSpec; reviewer?: AgentSpec; orchestrator?: AgentSpec };

/**
 * The agent, model and effort a footer shows. The node's own values win; what it has not
 * reported yet comes from the project's configuration, and a configured model or effort is
 * only borrowed when the node runs (or will run) that same agent.
 */
export function resolveAgentLine(actual: AgentSpec, configured: AgentSpec | undefined): AgentSpec {
	const agent = actual.agent || configured?.agent || "";
	const sameAgent = !!configured && (!actual.agent || actual.agent === configured.agent);
	return {
		agent,
		model: actual.model || (sameAgent ? configured.model : ""),
		effort: actual.effort || (sameAgent ? configured.effort : ""),
	};
}
