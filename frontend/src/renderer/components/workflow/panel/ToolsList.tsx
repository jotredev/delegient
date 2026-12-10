import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { formatClockTime } from "../../../lib/format-clock";
import { cn } from "../../../lib/utils";
import type { SessionSkill } from "../../../lib/workflow-panel-queries";
import type { SessionServer, ToolGroups } from "../../../lib/workflow-panel-model";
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

const callsClass = "mt-2 flex list-none flex-col gap-1 p-0";
const callClass = "grid grid-cols-[62px_minmax(0,1fr)] gap-2 text-[13px]";
const callLabel = "text-xs tabular-nums text-muted-foreground";

/**
 * What the agent used, as the mockup's three blocks: skills (with the catalog's description when it has
 * one), MCP servers with how often and each call's own summary (no invented purpose), and the servers it
 * started. A block with nothing says so.
 */
export function ToolsList({ groups, servers, skills }: { groups: ToolGroups; servers: readonly SessionServer[]; skills: readonly SessionSkill[] }) {
	const { t } = useTranslation();
	return (
		<div data-testid="tools-list">
			<PanelSection title={<Heading hint={t("workflow.activity.skillsHint")} title={t("workflow.activity.skills")} />}>
				{groups.skills.length === 0 ? (
					<PanelEmpty className="text-xs">{t("workflow.activity.noSkills")}</PanelEmpty>
				) : (
					<div className="flex flex-col gap-2">
						{groups.skills.map((skill) => {
							const description = skills.find((candidate) => candidate.name === skill.name)?.description;
							return (
								<Tool aside={formatClockTime(skill.firstAt)} data-testid="skill-row" key={skill.name} name={skill.name} tag={<Tag kind="skill">Skill</Tag>}>
									{description ? <p className="mt-1.5 mb-0 text-[13.5px]">{description}</p> : null}
								</Tool>
							);
						})}
					</div>
				)}
			</PanelSection>
			<PanelSection title={<Heading hint={t("workflow.activity.mcpsHint")} title={t("workflow.activity.mcps")} />}>
				{groups.mcps.length === 0 ? (
					<PanelEmpty className="text-xs">{t("workflow.activity.none")}</PanelEmpty>
				) : (
					<div className="flex flex-col gap-2">
						{groups.mcps.map((mcp) => (
							<Tool aside={t("workflow.activity.uses", { count: mcp.uses })} data-testid="mcp-row" key={mcp.server} name={mcp.server} tag={<Tag kind="mcp">MCP</Tag>}>
								<ul className={callsClass}>
									{mcp.calls.map((call) => (
										<li className={callClass} key={call.id}>
											<span className={callLabel}>{formatClockTime(call.at)}</span>
											<span className="[overflow-wrap:anywhere]">{call.summary || <span className="font-mono text-xs">{call.name}</span>}</span>
										</li>
									))}
								</ul>
							</Tool>
						))}
					</div>
				)}
			</PanelSection>
			<PanelSection title={<Heading hint={t("workflow.activity.serversHint")} title={t("workflow.activity.servers")} />}>
				{servers.length === 0 ? (
					<PanelEmpty className="text-xs">{t("workflow.activity.none")}</PanelEmpty>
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
