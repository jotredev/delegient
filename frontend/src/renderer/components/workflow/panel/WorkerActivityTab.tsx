import { useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { useWorkerCommands, useSessionMcpUsage, useWorkerEvents, useWorkerServers, useWorkerToolCalls, useWorkerToolSupport } from "../../../hooks/useWorkflowPanelData";
import { useLiveNow } from "../../../hooks/useLiveClock";
import type { WorkflowPlan } from "../../../hooks/useWorkflowPlanQuery";
import { formatClockTime, formatDurationSeconds } from "../../../lib/format-clock";
import { commandState, groupToolCalls, runningCommand } from "../../../lib/workflow-panel-model";
import { workerStateView } from "../../../lib/workflow-presentation";
import { Button } from "../../ui/button";
import { Segmented, SegmentedItem } from "../../ui/segmented";
import { WorkflowStatusPill } from "../WorkflowStatusPill";
import { CommandRow } from "./CommandRow";
import { PanelEmpty } from "./PanelEmpty";
import { PanelSection } from "./PanelSection";
import { ToolsList } from "./ToolsList";

type PlanNode = WorkflowPlan["nodes"][number];
type Sub = "tools" | "commands";

/** How long something has been going on, from the shared one-second clock. Mounted only while the agent works. */
function Elapsed({ since }: { since: string }) {
	const { t } = useTranslation();
	const now = useLiveNow();
	const seconds = Math.max(0, (now - Date.parse(since)) / 1000);
	return <span className="tabular-nums" data-testid="elapsed">{t("workflow.activity.elapsed", { duration: formatDurationSeconds(seconds) })}</span>;
}

const subItemClass = "h-[34px] px-2 text-[12.5px]";
const labelClass = "mt-2 text-xs text-muted-foreground first:mt-0";

/**
 * «Ahora mismo»: the node's state and since when, then the mockup's stacked lines: the file the agent is
 * editing, the command it is running and since when, each only when the daemon knows it. A worker that is
 * not working says it does nothing.
 */
function NowSection({ node, file, command, active }: { node: PlanNode; file: { path: string; since: string } | null; command: { text: string; since: string } | null; active: boolean }) {
	const { t } = useTranslation();
	const view = workerStateView(node.state);
	const since = command?.since ?? file?.since;
	return (
		<PanelSection data-testid="activity-now" title={t("workflow.activity.now")}>
			<div className="flex flex-wrap items-center gap-x-2.5 gap-y-1">
				<WorkflowStatusPill label={t(view.labelKey)} view={view} />
				<span className="text-control text-muted-foreground">{t("workflow.activity.since", { time: formatClockTime(node.stateSince) })}</span>
				{active ? <Elapsed since={node.stateSince} /> : null}
			</div>
			{since ? (
				<dl className="m-0 mt-2.5 flex flex-col gap-0.5 text-sm">
					{file ? (
						<>
							<dt className={labelClass}>{t("workflow.activity.currentFile")}</dt>
							<dd className="m-0 font-mono text-[12.5px] [overflow-wrap:anywhere]" data-testid="now-file">{file.path}</dd>
						</>
					) : null}
					{command ? (
						<>
							<dt className={labelClass}>{t("workflow.activity.currentCommand")}</dt>
							<dd className="m-0 font-mono text-[12.5px] [overflow-wrap:anywhere]" data-testid="now-command">$ {command.text}</dd>
						</>
					) : null}
					<dt className={labelClass}>{t("workflow.activity.sinceLabel")}</dt>
					<dd className="m-0 tabular-nums">
						{formatClockTime(since)} · <Elapsed since={since} />
					</dd>
				</dl>
			) : !active ? (
				<p className="mt-2 text-control text-muted-foreground">{t("workflow.activity.nowIdle")}</p>
			) : null}
		</PanelSection>
	);
}

/** Actividad: right now, then either the tools the agent used or the commands it ran (two sub-views). `agent` is the worker's resolved agent id (the node's own may be empty until it runs). */
export function WorkerActivityTab({ node, agent = node.agent }: { node: PlanNode; agent?: string }) {
	const { t } = useTranslation();
	const sessionId = node.workerSessionId;
	const { support, agentName } = useWorkerToolSupport(agent, sessionId);
	const [sub, setSub] = useState<Sub>("tools");
	const active = node.state === "working" || node.state === "fixing";
	const events = useWorkerEvents(sessionId, true, active ? 5000 : false);
	const commands = useWorkerCommands(sessionId, true, active ? 5000 : false);
	const servers = useWorkerServers(sessionId, true);
	const skillCalls = useWorkerToolCalls(sessionId, "skill", sub === "tools");
	const mcpCalls = useWorkerToolCalls(sessionId, "mcp", sub === "tools");
	const mcpUsage = useSessionMcpUsage(sessionId, sub === "tools");

	const serverList = useMemo(() => servers.data ?? [], [servers.data]);
	const commandCalls = useMemo(() => commands.data?.pages.flat() ?? [], [commands.data]);
	const running = runningCommand(commandCalls, serverList, active);
	const groups = useMemo(() => groupToolCalls([...(skillCalls.data ?? []), ...(mcpCalls.data ?? [])]), [skillCalls.data, mcpCalls.data]);
	const chronological = useMemo(() => [...commandCalls].reverse(), [commandCalls]);
	const commandCount = !sessionId ? "0" : commands.isSuccess ? `${chronological.length}${commands.hasNextPage ? "+" : ""}` : null;
	const file = events.data?.currentFile && active ? { path: events.data.currentFile.path, since: events.data.currentFile.since } : null;

	return (
		<div data-testid="worker-activity">
			<NowSection active={active} command={running ? { text: running.command, since: running.startedAt } : null} file={file} node={node} />
			<Segmented aria-label={t("workflow.activity.subLabel")} className="mt-2.5" display="full" onValueChange={(next) => setSub(next === "commands" ? "commands" : "tools")} value={sub}>
				<SegmentedItem className={subItemClass} value="tools">{t("workflow.activity.sub.tools")}</SegmentedItem>
				<SegmentedItem className={subItemClass} value="commands">
					{t("workflow.activity.sub.commands")}
					{commandCount !== null ? <span className="ml-1 inline-grid h-[18px] min-w-[18px] place-items-center rounded-full bg-(--sb-chip) px-[5px] text-[11px] tabular-nums" data-testid="command-count">{commandCount}</span> : null}
				</SegmentedItem>
			</Segmented>
			{!sessionId ? (
				<PanelSection title={t(sub === "tools" ? "workflow.activity.toolsTitle" : "workflow.activity.commandsTitle")}><PanelEmpty className="text-xs">{t(sub === "tools" ? "workflow.activity.noTools" : "workflow.activity.noCommands")}</PanelEmpty></PanelSection>
			) : sub === "tools" ? (
				skillCalls.isPending || mcpCalls.isPending || servers.isPending ? (
					<PanelSection><PanelEmpty>{t("workflow.activity.loading")}</PanelEmpty></PanelSection>
				) : skillCalls.isError || mcpCalls.isError ? (
					<PanelSection><PanelEmpty>{t("workflow.activity.error")}</PanelEmpty></PanelSection>
				) : (
					<ToolsList agentName={agentName} groups={groups} servers={serverList} support={support} usage={mcpUsage.data} />
				)
			) : commands.isPending ? (
				<PanelSection><PanelEmpty>{t("workflow.activity.loading")}</PanelEmpty></PanelSection>
			) : commands.isError ? (
				<PanelSection><PanelEmpty>{t("workflow.activity.error")}</PanelEmpty></PanelSection>
			) : chronological.length === 0 ? (
				<PanelSection title={t("workflow.activity.commandsTitle")}>
					<PanelEmpty className="text-xs">{support.topics.commands.reported ? t("workflow.activity.noCommands") : t("workflow.activity.notReported.commands", { agent: agentName || t("workflow.activity.thisAgent") })}</PanelEmpty>
				</PanelSection>
			) : (
				<PanelSection data-testid="commands-list">
					{commands.hasNextPage ? (
						<Button className="mb-2.5" disabled={commands.isFetchingNextPage} onClick={() => void commands.fetchNextPage()} size="sm" type="button" variant="secondary">
							{t("workflow.activity.loadMore")}
						</Button>
					) : null}
					<div className="flex flex-col gap-2">
						{chronological.map((call) => (
							<CommandRow call={call} key={call.id} serverRunning={serverList.some((server) => server.running && server.command === call.command)} state={commandState(call, serverList, active)} />
						))}
					</div>
				</PanelSection>
			)}
		</div>
	);
}
