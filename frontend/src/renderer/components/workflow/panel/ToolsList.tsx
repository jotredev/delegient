import { useMemo, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { UNKNOWN_TOOL_SUPPORT, type AgentToolSupport } from "../../../lib/agent-tool-support";
import { formatClockTime } from "../../../lib/format-clock";
import { formatTokens, formatUsd } from "../../../lib/usage-format";
import { cn } from "../../../lib/utils";
import type { SessionServer, ToolGroups } from "../../../lib/workflow-panel-model";
import type { McpUsage } from "../../../lib/workflow-panel-queries";
import { Tooltip, TooltipContent, TooltipTrigger } from "../../ui/tooltip";
import { PanelEmpty } from "./PanelEmpty";
import { PanelSection } from "./PanelSection";

const Heading = ({ title, hint }: { title: string; hint: string }) => (
	<>
		{title} <span className="text-xs font-normal">· {hint}</span>
	</>
);

const kinds = {
	skill: "bg-(--sb-green-bg) text-(--sb-green)",
	mcp: "bg-[color-mix(in_srgb,var(--sb-purple)_14%,transparent)] text-(--sb-purple)",
	server: "bg-(--sb-amber-bg) text-(--sb-amber)",
} as const;

/** The small coloured label that names the kind of tool: Skill, MCP or the server's state. */
function Tag({ kind, children }: { kind: keyof typeof kinds; children: ReactNode }) {
	return <span className={cn("mt-px inline-flex flex-none items-center gap-[5px] rounded-[5px] px-1.5 py-px text-[11px] font-medium", kinds[kind])}>{children}</span>;
}

/** One tool on its own `--sb-lane` box: the label, the name in mono and, at the right, a time or a count. */
function Tool({ tag, name, aside, children, ...rest }: { tag: ReactNode; name: string; aside?: string; children?: ReactNode } & { "data-testid": string }) {
	return (
		<div className="rounded-xl bg-(--sb-lane) px-3 py-2.5" {...rest}>
			<div className="flex min-w-0 items-start gap-2">
				{tag}
				<span className="min-w-0 font-mono text-xs leading-[1.45] [overflow-wrap:anywhere]">{name}</span>
				{aside ? <span className="ml-auto whitespace-nowrap text-xs tabular-nums text-muted-foreground">{aside}</span> : null}
			</div>
			{children}
		</div>
	);
}

const NO_USAGE: readonly McpUsage[] = [];
const basisKey = { measured_delta: "workflow.activity.mcpBasisMeasured", size_estimate: "workflow.activity.mcpBasisSize", mixed: "workflow.activity.mcpBasisMixed" } as const;

/**
 * What an MCP put into the context, as the daemon estimates it: the tokens split by how the model billed
 * them, and the cost. Every figure is optional and a missing one is simply not shown (never a 0). The
 * «aprox.» tag explains, per basis, how the number was obtained.
 */
function McpMetrics({ usage }: { usage: McpUsage }) {
	const { t, i18n } = useTranslation();
	const locale = i18n.language;
	const tokens = (value: number | null | undefined) => (typeof value === "number" ? formatTokens(value, locale) : null);
	const items = [
		{ id: "injected", label: t("workflow.activity.mcpInjected"), value: tokens(usage.injectedTokens) },
		{ id: "uncached", label: t("workflow.activity.mcpUncached"), value: tokens(usage.tokens?.uncachedInput) },
		{ id: "write", label: t("workflow.activity.mcpCacheWrite"), value: tokens(usage.tokens?.cacheWrite) },
		{ id: "read", label: t("workflow.activity.mcpCacheRead"), value: tokens(usage.tokens?.cacheRead) },
		{ id: "cost", label: t("workflow.activity.mcpCost"), value: typeof usage.costNanos === "number" ? formatUsd(usage.costNanos, locale) : null },
	].filter((item): item is { id: string; label: string; value: string } => item.value !== null);
	if (items.length === 0) return null;
	const basis = usage.basis ? basisKey[usage.basis] : undefined;
	return (
		<div className="mt-2 flex flex-wrap items-baseline gap-x-3 gap-y-1 text-xs" data-testid="mcp-metrics">
			<dl className="m-0 flex flex-wrap gap-x-3 gap-y-1">
				{items.map((item) => (
					<div className="flex items-baseline gap-1" data-testid={`mcp-metric-${item.id}`} key={item.id}>
						<dt className="text-muted-foreground">{item.label}</dt>
						<dd className="m-0 font-mono tabular-nums">{item.value}</dd>
					</div>
				))}
			</dl>
			<Tooltip>
				<TooltipTrigger asChild>
					<button className="cursor-help rounded-[5px] bg-(--sb-chip) px-1.5 py-px text-[11px] text-muted-foreground" data-testid="mcp-approx" type="button">
						{t("workflow.activity.mcpApprox")}
					</button>
				</TooltipTrigger>
				<TooltipContent className="max-w-64" data-testid="mcp-approx-tip">{t(basis ?? "workflow.activity.mcpBasisUnknown")}</TooltipContent>
			</Tooltip>
		</div>
	);
}

/** MCP rows in the API's order (busiest first) when usage exists; servers it does not list keep their order after them. */
export function orderMcps<T extends { server: string }>(mcps: readonly T[], usage: readonly McpUsage[]): T[] {
	if (usage.length === 0) return [...mcps];
	const rank = new Map(usage.map((entry, index) => [entry.server, index]));
	return mcps
		.map((mcp, index) => ({ mcp, index }))
		.sort((a, b) => (rank.get(a.mcp.server) ?? usage.length) - (rank.get(b.mcp.server) ?? usage.length) || a.index - b.index)
		.map((entry) => entry.mcp);
}

const callsClass = "mt-2 flex list-none flex-col gap-1 p-0";
const callClass = "grid grid-cols-[62px_minmax(0,1fr)] gap-2 text-[13px]";
const callLabel = "text-xs tabular-nums text-muted-foreground";

/**
 * What the agent used, as the mockup's three blocks: skills by name only (whoever installed a skill
 * knows what it is for), MCP servers with how often and each call's own summary (no invented purpose), and the servers it
 * started. A block with nothing says so.
 */
export function ToolsList({ groups, servers, usage = NO_USAGE, support = UNKNOWN_TOOL_SUPPORT, agentName = "" }: { groups: ToolGroups; servers: readonly SessionServer[]; usage?: readonly McpUsage[]; support?: AgentToolSupport; agentName?: string }) {
	const { t } = useTranslation();
	// An empty block says «none» only when the agent would have told us; otherwise it says it does not report that.
	const who = agentName || t("workflow.activity.thisAgent");
	const notReported = {
		skills: t("workflow.activity.notReported.skills", { agent: who }),
		mcp: t("workflow.activity.notReported.mcp", { agent: who }),
		servers: t("workflow.activity.notReported.servers", { agent: who }),
	};
	const empty = (topic: "skills" | "mcp" | "servers") => (
		<PanelEmpty className="text-xs">{support.topics[topic].reported ? t(topic === "skills" ? "workflow.activity.noSkills" : "workflow.activity.none") : notReported[topic]}</PanelEmpty>
	);
	const showUsage = support.topics.mcpUsage.reported;
	const mcps = useMemo(() => orderMcps(groups.mcps, usage), [groups.mcps, usage]);
	const usageOf = useMemo(() => new Map(usage.map((entry) => [entry.server, entry])), [usage]);
	return (
		<div data-testid="tools-list">
			<PanelSection title={<Heading hint={t("workflow.activity.skillsHint")} title={t("workflow.activity.skills")} />}>
				{groups.skills.length === 0 ? (
					empty("skills")
				) : (
					<div className="flex flex-col gap-2">
						{groups.skills.map((skill) => (
							<Tool data-testid="skill-row" key={skill.name} name={skill.name} tag={<Tag kind="skill">Skill</Tag>} />
						))}
					</div>
				)}
			</PanelSection>
			<PanelSection title={<Heading hint={t("workflow.activity.mcpsHint")} title={t("workflow.activity.mcps")} />}>
				{groups.mcps.length === 0 ? (
					empty("mcp")
				) : (
					<div className="flex flex-col gap-2">
						{mcps.map((mcp) => (
							<Tool aside={t("workflow.activity.uses", { count: mcp.uses })} data-testid="mcp-row" key={mcp.server} name={mcp.server} tag={<Tag kind="mcp">MCP</Tag>}>
								{showUsage && usageOf.get(mcp.server) ? <McpMetrics usage={usageOf.get(mcp.server) as McpUsage} /> : null}
								<ul className={callsClass}>
									{mcp.calls.map((call) => (
										<li className="text-[13px] [overflow-wrap:anywhere]" key={call.id}>
											{call.summary || <span className="font-mono text-xs">{call.name}</span>}
										</li>
									))}
								</ul>
							</Tool>
						))}
						{showUsage ? null : <p className="text-xs text-muted-foreground" data-testid="mcp-usage-not-reported">{t("workflow.activity.notReported.mcpUsage", { agent: who })}</p>}
					</div>
				)}
			</PanelSection>
			<PanelSection title={<Heading hint={t("workflow.activity.serversHint")} title={t("workflow.activity.servers")} />}>
				{servers.length === 0 ? (
					empty("servers")
				) : (
					<div className="flex flex-col gap-2">
						{servers.map((server) => (
							<Tool
								data-testid="server-row"
								key={server.id}
								name={server.command}
								tag={
									<Tag kind="server">
										{server.running ? <span aria-hidden="true" className="size-[9px] shrink-0 rounded-full border-[1.5px] border-current/30 border-t-current motion-safe:animate-spin" /> : null}
										{t(server.running ? "workflow.activity.serverOn" : "workflow.activity.serverOff")}
									</Tag>
								}
							>
								<dl className={cn(callsClass, "m-0 mt-2")}>
									<div className={callClass}>
										<dt className={callLabel}>{t("workflow.activity.address")}</dt>
										<dd className="m-0 font-mono text-xs [overflow-wrap:anywhere]">{server.url}</dd>
									</div>
									<div className={callClass}>
										<dt className={callLabel}>{t("workflow.activity.schedule")}</dt>
										<dd className="m-0 tabular-nums">
											{server.stoppedAt
												? t("workflow.activity.serverRange", { from: formatClockTime(server.startedAt), to: formatClockTime(server.stoppedAt) })
												: t("workflow.activity.serverRangeOpen", { from: formatClockTime(server.startedAt) })}
										</dd>
									</div>
								</dl>
							</Tool>
						))}
					</div>
				)}
			</PanelSection>
		</div>
	);
}
