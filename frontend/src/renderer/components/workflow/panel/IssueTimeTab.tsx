import { agentLabel } from "@aoagents/product-ui";
import { type CSSProperties, useCallback, useMemo } from "react";
import { useTranslation } from "react-i18next";
import { TriangleAlert } from "@/components/app-icons";
import { useLiveNow } from "../../../hooks/useLiveClock";
import { useWorkflowPlanTime } from "../../../hooks/useWorkflowPanelData";
import type { WorkflowPlan } from "../../../hooks/useWorkflowPlanQuery";
import { defaultAxis } from "../../../lib/charts/timeline-option";
import { formatClockTime, formatDurationSeconds, formatTimeOfDay } from "../../../lib/format-clock";
import { mapId } from "../../../lib/workflow-graph";
import { segmentLabelKey, subIssueNodes, type PlanNode } from "../../../lib/workflow-panel-model";
import { issueTimeRows, liveRates, workClock, workerSegments, workersToTimeline } from "../../../lib/workflow-time-model";
import { cn } from "../../../lib/utils";
import { ChartSlot } from "../../charts/ChartSlot";
import { LazyTimelineChart } from "../../charts/LazyCharts";
import { Pressable } from "../../ui/pressable";
import type { WorkflowSelection } from "../WorkflowMapContext";
import { LiveDuration, useLiveSeconds } from "./LiveDuration";
import { PanelEmpty } from "./PanelEmpty";
import { PanelSection } from "./PanelSection";
import { StateSwatch } from "./StateSwatch";

const formatChartDuration = (ms: number) => formatDurationSeconds(ms / 1000);
const CHART_ROW_HEIGHT = 38;
const RUNNING: ReadonlySet<WorkflowPlan["status"]> = new Set(["running", "syncing"]);
const tone = (value: string) => ({ "--c": value }) as CSSProperties;

type PlanTimeData = NonNullable<ReturnType<typeof useWorkflowPlanTime>["data"]>;

function useStateLabel() {
	const { t } = useTranslation();
	return useCallback((state: string) => {
		const key = segmentLabelKey(state);
		return key ? t(key) : state;
	}, [t]);
}

/** The issue's clocks: real time, summed agent work (it grows by one second per worker working), the estimate and the difference. */
function IssueHero({ plan, time, since, working }: { plan: WorkflowPlan; time: PlanTimeData; since: number; working: number }) {
	const { t, i18n } = useTranslation();
	const totals = time.totals;
	const running = RUNNING.has(plan.status);
	const work = useLiveSeconds(totals.agentWorkSeconds, working, since);
	const { total } = useMemo(() => issueTimeRows(plan, time), [plan, time]);
	const diff = total.estimate === null ? null : Math.round(work) - total.estimate;
	const factor = new Intl.NumberFormat(i18n.language, { maximumFractionDigits: 1, minimumFractionDigits: 1 }).format(totals.parallelFactor);
	return (
		<PanelSection data-testid="issue-time-hero">
			<div className="grid grid-cols-[repeat(auto-fit,minmax(150px,1fr))] gap-3">
				<div className="flex flex-col gap-0.5">
					<b className="text-[26px] font-medium leading-tight tabular-nums" data-testid="issue-elapsed">
						<LiveDuration baseSeconds={totals.issueElapsedSeconds} className="tabular-nums" deltaPerSecond={running ? 1 : 0} since={since} />
					</b>
					<span className="text-control text-muted-foreground">
						{t("workflow.issue.time.real")}
						{plan.startedAt ? <> · {t("workflow.issue.time.since", { time: formatClockTime(plan.startedAt) })}</> : null}
						{running ? <> · <span className="font-medium text-(--sb-green)">{t("workflow.time.live")}</span></> : null}
					</span>
				</div>
				<div className="flex flex-col gap-0.5">
					<b className="mt-[5px] text-xl font-medium leading-tight tabular-nums text-muted-foreground" data-testid="issue-agent-work">
						<LiveDuration baseSeconds={totals.agentWorkSeconds} className="tabular-nums" deltaPerSecond={working} since={since} />
					</b>
					<span className="text-control text-muted-foreground">
						{t("workflow.issue.time.agents")} · {t("workflow.issue.time.workingNow", { count: working })}
					</span>
				</div>
				<div className="flex flex-col gap-0.5">
					<b className="mt-[5px] text-xl font-medium leading-tight tabular-nums text-muted-foreground" data-testid="issue-estimate-total">
						{total.estimate === null ? t("workflow.issue.noEstimate") : formatDurationSeconds(total.estimate)}
					</b>
					<span className="text-control text-muted-foreground">{t("workflow.issue.time.estimate")}</span>
				</div>
			</div>
			<div className="mt-3 flex flex-col gap-1.5 border-t border-(--sb-chip) pt-2.5 text-control text-muted-foreground">
				{diff !== null ? (
					<span className="w-fit rounded-full bg-[color-mix(in_srgb,var(--c)_14%,transparent)] px-[9px] py-0.5 text-xs font-medium text-(--c)" data-testid="issue-estimate-diff" style={tone(diff > 0 ? "var(--sb-amber)" : "var(--sb-green)")}>
						{diff > 0 ? t("workflow.time.over", { duration: formatDurationSeconds(diff) }) : t("workflow.time.under", { duration: formatDurationSeconds(-diff) })}
					</span>
				) : null}
				<span data-testid="issue-parallel">{t("workflow.issue.time.parallel", { factor })}</span>
				<span data-testid="issue-waits">{t("workflow.issue.time.waits", { duration: formatDurationSeconds(totals.waitSeconds) })}</span>
			</div>
		</PanelSection>
	);
}

/** The Gantt of the whole issue: one row per worker. It ticks (and draws «now») only while a worker's segment is open. */
function IssueTimeline({ plan, time, since }: { plan: WorkflowPlan; time: PlanTimeData; since: number }) {
	const { t } = useTranslation();
	const labelOf = useStateLabel();
	const rowLabelOf = useCallback((node: PlanNode) => `#${node.subIssue.number} · ${node.agent ? agentLabel(node.agent) : t("workflow.role.worker")}`, [t]);
	const timeline = useMemo(() => workersToTimeline(plan, time.segments, labelOf, rowLabelOf), [plan, time.segments, labelOf, rowLabelOf]);
	const hasOpen = timeline.items.some((item) => item.end === null);
	const tick = useLiveNow(hasOpen);
	const lastEnd = timeline.items.reduce((latest, item) => Math.max(latest, item.end ?? item.start), 0);
	const now = hasOpen ? Math.max(tick, since) : lastEnd;
	// The axis grows once a minute, not every second, so a zoom the person made does not slide under them.
	const minute = Math.floor(now / 60_000);
	const axis = useMemo(() => defaultAxis(timeline.items, (minute + 1) * 60_000), [timeline.items, minute]);
	const states = useMemo(() => [...new Set(timeline.items.map((item) => item.rowId && time.segments.find((segment) => String(segment.id) === item.id)?.state).filter((state): state is string => Boolean(state)))], [timeline.items, time.segments]);
	if (timeline.rows.length === 0 || timeline.items.length === 0) return null;
	return (
		<PanelSection data-testid="issue-timeline" title={t("workflow.issue.time.timeline")}>
			<ChartSlot errorLabel={t("workflow.time.chartError")} height={timeline.rows.length * CHART_ROW_HEIGHT + 62} loadingLabel={t("workflow.time.chartLoading")}>
				<LazyTimelineChart
					ariaLabel={t("workflow.issue.time.chartLabel")}
					axis={axis}
					formatDuration={formatChartDuration}
					formatTime={formatTimeOfDay}
					hint={t("workflow.time.chartHint")}
					items={timeline.items}
					live={timeline.live}
					now={now}
					nowLabel={t("workflow.time.now")}
					rowHeight={CHART_ROW_HEIGHT}
					rows={timeline.rows}
				/>
			</ChartSlot>
			<ul className="mt-2 flex flex-wrap gap-x-3.5 gap-y-1 text-control text-muted-foreground" data-testid="issue-legend">
				{states.map((state) => (
					<li className="inline-flex items-center gap-1.5" key={state}>
						<StateSwatch state={state} />
						{labelOf(state)}
					</li>
				))}
			</ul>
		</PanelSection>
	);
}

/** «Por worker»: the chart's numbers as a table, with a row per worker that opens it and the issue total last. */
function PerWorker({ plan, time, since, onSelect }: { plan: WorkflowPlan; time: PlanTimeData; since: number; onSelect: (selection: WorkflowSelection) => void }) {
	const { t } = useTranslation();
	const { rows, total } = useMemo(() => issueTimeRows(plan, time), [plan, time]);
	const nodes = subIssueNodes(plan);
	const working = nodes.reduce((sum, node) => sum + liveRates(workerSegments(time.segments, node.id)).work, 0);
	const head = "px-2 pb-1.5 text-left text-xs font-medium text-muted-foreground";
	const cell = "px-2 py-2 tabular-nums";
	return (
		<PanelSection data-testid="issue-per-worker" title={t("workflow.issue.time.perWorker")}>
			<table className="w-full border-collapse text-[13.5px]">
				<caption className="sr-only">{t("workflow.issue.time.perWorker")}</caption>
				<thead>
					<tr>
						<th className={head} scope="col">{t("workflow.issue.time.colWorker")}</th>
						<th className={cn(head, "text-right")} scope="col">{t("workflow.issue.time.colWork")}</th>
						<th className={cn(head, "text-right")} scope="col">{t("workflow.issue.time.colWaits")}</th>
						<th className={cn(head, "text-right")} scope="col">{t("workflow.issue.time.colEstimate")}</th>
					</tr>
				</thead>
				<tbody>
					{rows.map((row) => {
						const node = nodes.find((candidate) => candidate.id === row.nodeId) as PlanNode;
						const clock = workClock(node, time, since);
						const hasStopped = workerSegments(time.segments, node.id).some((segment) => segment.state === "stopped");
						const overrun = node.timing.overrun;
						return (
							<tr className="border-t border-(--sb-chip) align-top" data-testid="per-worker-row" key={row.nodeId}>
								<td className="px-2 py-2">
									<Pressable
										aria-label={`${t("workflow.summary.openWorker", { number: node.subIssue.number })}, ${node.subIssue.title}`}
										className="w-full rounded-md text-left focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring"
										onClick={() => onSelect({ nodeId: mapId.worker(node.id) })}
									>
										<span className="mr-1.5 font-mono text-xs text-muted-foreground">#{node.subIssue.number}</span>
										<span className="[overflow-wrap:anywhere]">{node.subIssue.title}</span>
									</Pressable>
									<span className="block text-xs text-muted-foreground">
										{node.agent ? agentLabel(node.agent) : null}
										{hasStopped ? ` · ${t("workflow.time.stoppedNotCounted")}` : null}
									</span>
								</td>
								<td className={cn(cell, "text-right")}>{row.idle ? "—" : <LiveDuration baseSeconds={clock.base} deltaPerSecond={clock.rate} since={clock.since} />}</td>
								<td className={cn(cell, "text-right")}>{row.idle ? "—" : formatDurationSeconds(row.wait)}</td>
								<td className={cn(cell, "text-right", overrun && "text-(--sb-amber)")}>
									{overrun ? (
										<>
											<TriangleAlert aria-hidden="true" className="mr-1 inline size-3.5 align-text-bottom" />
											<span className="sr-only">{t("workflow.issue.time.overrunRow")}: </span>
										</>
									) : null}
									{row.estimate === null ? t("workflow.issue.noEstimate") : formatDurationSeconds(row.estimate)}
								</td>
							</tr>
						);
					})}
					<tr className="border-t border-(--sb-line,var(--sb-chip)) font-medium" data-testid="per-worker-total">
						<th className="px-2 py-2 text-left font-medium" scope="row">{t("workflow.issue.time.total")}</th>
						<td className={cn(cell, "text-right")}>
							<LiveDuration baseSeconds={total.work} className="tabular-nums" deltaPerSecond={working} since={since} />
						</td>
						<td className={cn(cell, "text-right")}>{formatDurationSeconds(total.wait)}</td>
						<td className={cn(cell, "text-right")}>{total.estimate === null ? t("workflow.issue.noEstimate") : formatDurationSeconds(total.estimate)}</td>
					</tr>
				</tbody>
			</table>
		</PanelSection>
	);
}

/**
 * Tiempo of the issue: real time and summed agent work as live clocks, the estimate and what the orchestrator's agents do in
 * parallel, a timeline with one row per worker, and the table behind it. Every sum is the daemon's, with stopped time left out.
 */
export function IssueTimeTab({ plan, onSelect }: { plan: WorkflowPlan; onSelect?: (selection: WorkflowSelection) => void }) {
	const { t } = useTranslation();
	const time = useWorkflowPlanTime(plan.id, true);
	if (time.isPending) return <PanelSection title={t("workflow.tab.time")}><PanelEmpty>{t("workflow.issue.time.loading")}</PanelEmpty></PanelSection>;
	if (time.isError) return <PanelSection title={t("workflow.tab.time")}><PanelEmpty>{t("workflow.issue.time.error")}</PanelEmpty></PanelSection>;
	const since = time.dataUpdatedAt;
	const working = subIssueNodes(plan).reduce((sum, node) => sum + liveRates(workerSegments(time.data.segments, node.id)).work, 0);
	return (
		<div data-testid="issue-time">
			<IssueHero plan={plan} since={since} time={time.data} working={working} />
			<IssueTimeline plan={plan} since={since} time={time.data} />
			<PerWorker onSelect={onSelect ?? noop} plan={plan} since={since} time={time.data} />
		</div>
	);
}

const noop = () => undefined;
