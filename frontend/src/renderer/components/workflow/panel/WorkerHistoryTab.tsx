import { agentLabel } from "@aoagents/product-ui";
import { useVirtualizer } from "@tanstack/react-virtual";
import { useLayoutEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { useWorkerEvents, useWorkerPrs, useWorkerSegments, useWorkerServers } from "../../../hooks/useWorkflowPanelData";
import type { WorkflowPlan } from "../../../hooks/useWorkflowPlanQuery";
import { formatClockTime } from "../../../lib/format-clock";
import { buildHistoryEvents, type HistoryEvent, type HistoryText } from "../../../lib/workflow-panel-model";
import { SESSION_EVENTS_LIMIT } from "../../../lib/workflow-panel-queries";
import { toneClass } from "../../../lib/workflow-presentation";
import { cn } from "../../../lib/utils";
import { PanelEmpty } from "./PanelEmpty";
import { PanelSection } from "./PanelSection";

type PlanNode = WorkflowPlan["nodes"][number];

/** Past this many events the list renders only the rows on screen. */
const VIRTUALIZE_ABOVE = 200;
const ESTIMATED_ROW = 62;

function useText() {
	const { t } = useTranslation();
	return (text: HistoryText) => ("key" in text ? t(text.key, text.values) : text.text);
}

/** One moment: time, a toned dot and the type in words, then what happened (and a detail). */
function HistoryRow({ event }: { event: HistoryEvent }) {
	const { t } = useTranslation();
	const text = useText();
	return (
		<li className={cn("grid grid-cols-[4.5rem_minmax(0,1fr)] gap-x-3 py-2", toneClass(event.tone))} data-event-type={event.type} data-testid="history-event">
			<time className="pt-px text-xs tabular-nums text-muted-foreground" dateTime={event.at}>{formatClockTime(event.at)}</time>
			<div className="min-w-0 text-control">
				<span className="flex items-center gap-1.5 text-xs font-medium text-(--wf-tone)">
					<span aria-hidden="true" className="size-1.5 shrink-0 rounded-full bg-current" />
					{t(`workflow.history.type.${event.type}`)}
				</span>
				<p className={cn("[overflow-wrap:anywhere]", event.mono && "font-mono text-xs")}>{text(event.title)}</p>
				{event.detail ? <p className={cn("text-xs text-muted-foreground [overflow-wrap:anywhere]", event.monoDetail && "font-mono")}>{text(event.detail)}</p> : null}
			</div>
		</li>
	);
}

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
		<ol className="relative" data-testid="history-virtual" ref={listRef} style={{ height: virtualizer.getTotalSize() }}>
			{virtualizer.getVirtualItems().map((item) => (
				<div
					className="absolute left-0 top-0 w-full"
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
export function WorkerHistoryTab({ plan, node }: { plan: WorkflowPlan; node: PlanNode }) {
	const { t } = useTranslation();
	const sessionId = node.workerSessionId;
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
			<PanelSection title={`${title} · ${t("workflow.history.count", { count: list.length })}`}>
				{list.length === 0 ? (
					<PanelEmpty>{t("workflow.panel.noData")}</PanelEmpty>
				) : list.length > VIRTUALIZE_ABOVE ? (
					<VirtualEvents events={list} />
				) : (
					<ol className="flex flex-col divide-y divide-(--sb-chip)">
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
