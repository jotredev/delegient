import { agentLabel } from "@aoagents/product-ui";
import { useVirtualizer } from "@tanstack/react-virtual";
import { type CSSProperties, useLayoutEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { useWorkerEvents, useWorkerPrs, useWorkerSegments, useWorkerServers, useWorkerToolSupport } from "../../../hooks/useWorkflowPanelData";
import type { WorkflowPlan } from "../../../hooks/useWorkflowPlanQuery";
import { formatClockTime } from "../../../lib/format-clock";
import { buildHistoryEvents, type HistoryEvent, type HistoryText, type HistoryType } from "../../../lib/workflow-panel-model";
import { SESSION_EVENTS_LIMIT } from "../../../lib/workflow-panel-queries";
import { cn } from "../../../lib/utils";
import { PanelEmpty } from "./PanelEmpty";
import { PanelSection } from "./PanelSection";

type PlanNode = WorkflowPlan["nodes"][number];

/** Past this many events the list renders only the rows on screen. */
const VIRTUALIZE_ABOVE = 200;
const ESTIMATED_ROW = 70;

function useText() {
	const { t } = useTranslation();
	return (text: HistoryText) => ("key" in text ? t(text.key, text.values) : text.text);
}

/** The colour of each kind of moment, as the mockup sets it (a failure turns coral). */
const TYPE_COLOR: Record<HistoryType, string> = {
	plan: "var(--color-muted-foreground)",
	prompt: "var(--color-foreground)",
	command: "var(--sb-blue)",
	skill: "var(--sb-green)",
	mcp: "var(--sb-purple)",
	server: "var(--sb-amber)",
	commit: "var(--color-foreground)",
	pr: "var(--sb-blue)",
	integration: "var(--sb-purple)",
	ci: "var(--sb-green)",
	review: "var(--sb-coral)",
	state: "var(--color-muted-foreground)",
	read: "var(--color-muted-foreground)",
	edit: "var(--sb-blue)",
};

/** One moment on the rail: a ringed dot, the kind in words and the time on one line, then what happened and a detail. */
function HistoryRow({ event }: { event: HistoryEvent }) {
	const { t } = useTranslation();
	const text = useText();
	const color = event.failed ? "var(--sb-coral)" : TYPE_COLOR[event.type];
	return (
		<li className="relative pb-3.5" data-event-type={event.type} data-testid="history-event" style={{ "--wf-event": color } as CSSProperties}>
			<span aria-hidden="true" className="absolute -left-[18px] top-[5px] size-2.5 rounded-full border-2 border-(--wf-event) bg-(--sb-card)" />
			<div className="flex items-center gap-2">
				<span className="text-[11.5px] font-medium text-(--wf-event)">{t(`workflow.history.type.${event.type}`)}</span>
				<time className="ml-auto text-xs tabular-nums text-muted-foreground" dateTime={event.at}>{formatClockTime(event.at)}</time>
			</div>
			<p className="mt-0.5 text-sm [overflow-wrap:anywhere]">
				{event.type === "command" ? (
					<span className="inline-block rounded-md bg-(--sb-lane) px-[7px] py-0.5 font-mono text-xs"><span aria-hidden="true" className="select-none text-(--sb-green)">$ </span>{text(event.title)}</span>
				) : event.mono ? (
					<span className="font-mono text-xs">{text(event.title)}</span>
				) : (
					text(event.title)
				)}
			</p>
			{event.detail ? <p className={cn("mt-0.5 text-control text-muted-foreground [overflow-wrap:anywhere]", event.monoDetail && "font-mono")}>{text(event.detail)}</p> : null}
		</li>
	);
}

const RAIL = "relative pl-[18px] before:absolute before:bottom-1.5 before:left-1 before:top-1.5 before:w-[1.5px] before:bg-(--sb-chip) before:content-['']";

/** The long timeline: only the rows near the viewport are in the DOM. The panel's own pane is the scroller. */
function VirtualEvents({ events }: { events: readonly HistoryEvent[] }) {
	const listRef = useRef<HTMLOListElement>(null);
	const [margin, setMargin] = useState(0);
	useLayoutEffect(() => {
		const list = listRef.current;
		const scroller = list?.closest<HTMLElement>("[data-panel-scroll]");
		if (!list || !scroller) return;
		setMargin(list.getBoundingClientRect().top - scroller.getBoundingClientRect().top + scroller.scrollTop);
	}, []);
	const virtualizer = useVirtualizer({
		count: events.length,
		getScrollElement: () => listRef.current?.closest<HTMLElement>("[data-panel-scroll]") ?? null,
		estimateSize: () => ESTIMATED_ROW,
		getItemKey: (index) => events[index]?.id ?? index,
		initialRect: { width: 0, height: 640 },
		overscan: 8,
		scrollMargin: margin,
	});
	return (
		<ol className={RAIL} data-testid="history-virtual" ref={listRef} style={{ height: virtualizer.getTotalSize() }}>
			{virtualizer.getVirtualItems().map((item) => (
				<div
					className="absolute left-[18px] right-0 top-0"
					data-index={item.index}
					key={item.key}
					ref={virtualizer.measureElement}
					style={{ transform: `translateY(${item.start - virtualizer.options.scrollMargin}px)` }}
				>
					<HistoryRow event={events[item.index] as HistoryEvent} />
				</div>
			))}
		</ol>
	);
}

/**
 * Historial: everything the worker did, oldest first. It merges the daemon's timeline (commands,
 * skills, MCP calls, file reads and edits, prompts, review rounds, PR and CI changes) with the node's
 * time segments (stopped time reads as «Detenido»), the PR's commits and its servers, and says what
 * Delegient does not keep.
 */
export function WorkerHistoryTab({ plan, node, agent = node.agent }: { plan: WorkflowPlan; node: PlanNode; agent?: string }) {
	const { t } = useTranslation();
	const sessionId = node.workerSessionId;
	const { support, agentName } = useWorkerToolSupport(agent, sessionId);
	const events = useWorkerEvents(sessionId, true);
	const segments = useWorkerSegments(plan.id, node.id, true);
	const servers = useWorkerServers(sessionId, true);
	const prs = useWorkerPrs(node.pr ? sessionId : null, true);
	const pr = prs.data?.find((candidate) => candidate.number === node.pr?.number) ?? prs.data?.[0];
	const reviewer = node.reviewer?.agent ? agentLabel(node.reviewer.agent) : t("workflow.role.reviewer");

	const list = useMemo(
		() =>
			buildHistoryEvents({
				events: events.data?.events ?? [],
				segments: segments.data ?? [],
				nodeId: node.id,
				commits: pr?.commits ?? [],
				servers: servers.data ?? [],
				reviewer,
			}),
		[events.data, segments.data, node.id, pr?.commits, servers.data, reviewer],
	);

	const title = t("workflow.history.title");
	if ((sessionId && events.isPending) || segments.isPending) return <PanelSection title={title}><PanelEmpty>{t("workflow.history.loading")}</PanelEmpty></PanelSection>;
	if (events.isError || segments.isError) return <PanelSection title={title}><PanelEmpty>{t("workflow.history.error")}</PanelEmpty></PanelSection>;
	const truncated = (events.data?.events.length ?? 0) >= SESSION_EVENTS_LIMIT;
	return (
		<div data-testid="worker-history">
			<PanelSection title={<>{title} <span className="font-normal">· {t("workflow.history.count", { count: list.length })}</span></>}>
				{sessionId && support.reportsNothing ? (
					<p className="mb-2.5 text-control text-muted-foreground" data-testid="history-not-reported">{t("workflow.history.notReported", { agent: agentName || t("workflow.activity.thisAgent") })}</p>
				) : null}
				{list.length === 0 ? (
					<PanelEmpty>{t("workflow.panel.noData")}</PanelEmpty>
				) : list.length > VIRTUALIZE_ABOVE ? (
					<VirtualEvents events={list} />
				) : (
					<ol className={cn(RAIL, "[&>li:last-child]:pb-0")}>
						{list.map((event) => (
							<HistoryRow event={event} key={event.id} />
						))}
					</ol>
				)}
				{truncated ? <p className="mt-2.5 text-control text-muted-foreground">{t("workflow.history.truncated", { count: SESSION_EVENTS_LIMIT })}</p> : null}
				<p className="mt-2.5 text-control text-muted-foreground" data-testid="history-partial">{t("workflow.history.partial")}</p>
			</PanelSection>
		</div>
	);
}
