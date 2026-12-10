import { useTranslation } from "react-i18next";
import { formatClockTime } from "../../../lib/format-clock";
import type { SessionSkill } from "../../../lib/workflow-panel-queries";
import type { SessionServer, ToolGroups } from "../../../lib/workflow-panel-model";
import { WorkflowStatusPill } from "../WorkflowStatusPill";
import { PanelEmpty } from "./PanelEmpty";
import { PanelSection } from "./PanelSection";

const Heading = ({ title, hint }: { title: string; hint: string }) => (
	<>
		{title} <span className="font-normal">· {hint}</span>
	</>
);

const rowClass = "border-t border-(--sb-chip) py-2.5 first:border-t-0 first:pt-0 last:pb-0";

/**
 * What the agent used: skills (with the catalog's description when it has one), MCP servers with how
 * often and each call's own summary (no invented purpose), and the servers it started.
 */
export function ToolsList({ groups, servers, skills }: { groups: ToolGroups; servers: readonly SessionServer[]; skills: readonly SessionSkill[] }) {
	const { t } = useTranslation();
	if (groups.skills.length === 0 && groups.mcps.length === 0 && servers.length === 0) {
		return <PanelSection><PanelEmpty>{t("workflow.activity.noTools")}</PanelEmpty></PanelSection>;
	}
	return (
		<div data-testid="tools-list">
			<PanelSection title={<Heading hint={t("workflow.activity.skillsHint")} title={t("workflow.activity.skills")} />}>
				{groups.skills.length === 0 ? (
					<PanelEmpty>{t("workflow.activity.none")}</PanelEmpty>
				) : (
					groups.skills.map((skill) => {
						const description = skills.find((candidate) => candidate.name === skill.name)?.description;
						return (
							<div className={rowClass} data-testid="skill-row" key={skill.name}>
								<div className="flex items-baseline gap-2">
									<span className="min-w-0 flex-1 font-mono text-xs [overflow-wrap:anywhere]">{skill.name}</span>
									<span className="whitespace-nowrap text-xs tabular-nums text-muted-foreground">{formatClockTime(skill.firstAt)}</span>
								</div>
								{description ? <p className="mt-1 text-muted-foreground">{description}</p> : null}
							</div>
						);
					})
				)}
			</PanelSection>
			<PanelSection title={<Heading hint={t("workflow.activity.mcpsHint")} title={t("workflow.activity.mcps")} />}>
				{groups.mcps.length === 0 ? (
					<PanelEmpty>{t("workflow.activity.none")}</PanelEmpty>
				) : (
					groups.mcps.map((mcp) => (
						<div className={rowClass} data-testid="mcp-row" key={mcp.server}>
							<div className="flex items-baseline gap-2">
								<span className="min-w-0 flex-1 font-mono text-xs [overflow-wrap:anywhere]">{mcp.server}</span>
								<span className="whitespace-nowrap text-xs tabular-nums text-muted-foreground">{t("workflow.activity.uses", { count: mcp.uses })}</span>
							</div>
							<ul className="mt-1.5 flex flex-col gap-1">
								{mcp.calls.map((call) => (
									<li className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-2.5 text-control" key={call.id}>
										<span className="text-xs tabular-nums text-muted-foreground">{formatClockTime(call.at)}</span>
										<span className="[overflow-wrap:anywhere]">{call.summary || <span className="font-mono text-xs">{call.name}</span>}</span>
									</li>
								))}
							</ul>
						</div>
					))
				)}
			</PanelSection>
			<PanelSection title={<Heading hint={t("workflow.activity.serversHint")} title={t("workflow.activity.servers")} />}>
				{servers.length === 0 ? (
					<PanelEmpty>{t("workflow.activity.none")}</PanelEmpty>
				) : (
					servers.map((server) => (
						<div className={rowClass} data-testid="server-row" key={server.id}>
							<div className="flex items-center gap-2">
								<span className="min-w-0 flex-1 font-mono text-xs [overflow-wrap:anywhere]">{server.command}</span>
								<WorkflowStatusPill
									label={t(server.running ? "workflow.activity.serverOn" : "workflow.activity.serverOff")}
									view={server.running ? { tone: "working", glyph: "spinner" } : { tone: "idle", glyph: "dot" }}
								/>
							</div>
							<dl className="mt-1.5 grid grid-cols-[auto_minmax(0,1fr)] gap-x-3 gap-y-0.5 text-control">
								<dt className="text-muted-foreground">{t("workflow.activity.address")}</dt>
								<dd className="font-mono text-xs [overflow-wrap:anywhere]">{server.url}</dd>
								<dt className="text-muted-foreground">{t("workflow.activity.schedule")}</dt>
								<dd className="tabular-nums">
									{server.stoppedAt
										? t("workflow.activity.serverRange", { from: formatClockTime(server.startedAt), to: formatClockTime(server.stoppedAt) })
										: t("workflow.activity.serverRangeOpen", { from: formatClockTime(server.startedAt) })}
								</dd>
							</dl>
						</div>
					))
				)}
			</PanelSection>
		</div>
	);
}
