import { type CSSProperties, useCallback, useMemo } from "react";
import { useTranslation } from "react-i18next";
import { TriangleAlert } from "@/components/app-icons";
import { useWorkerTime } from "../../../hooks/useWorkflowPanelData";
import { useLiveNow } from "../../../hooks/useLiveClock";
import type { WorkflowPlan } from "../../../hooks/useWorkflowPlanQuery";
import { defaultAxis } from "../../../lib/charts/timeline-option";
import { formatClockTime, formatDurationSeconds, formatTimeOfDay } from "../../../lib/format-clock";
import { segmentLabelKey, type WorkflowSegment } from "../../../lib/workflow-panel-model";
import { liveRates, openSegment, segmentClass, segmentColor, segmentSeconds, segmentsToTimeline, timeBreakdown, workerSegments } from "../../../lib/workflow-time-model";
import { cn } from "../../../lib/utils";
import { ChartSlot } from "../../charts/ChartSlot";
import { LazyStackedBarChart, LazyTimelineChart } from "../../charts/LazyCharts";
import { LiveDuration, useLiveSeconds } from "./LiveDuration";
import { PanelEmpty } from "./PanelEmpty";
import { PanelSection } from "./PanelSection";

type PlanNode = WorkflowPlan["nodes"][number];

const formatChartDuration = (ms: number) => formatDurationSeconds(ms / 1000);
const formatSeconds = (seconds: number) => formatDurationSeconds(seconds);
const formatShare = (fraction: number) => `${Math.round(fraction * 100)} %`;
const CHART_ROW_HEIGHT = 38;
const BAR_HEIGHT = 12;

function useStateLabel() {
	const { t } = useTranslation();
	return useCallback((state: string) => {
		const key = segmentLabelKey(state);
		return key ? t(key) : state;
	}, [t]);
}

/** The colour chip of a state: a filled square, or a dashed outline for stopped time (a gap that does not count). */
function Swatch({ state }: { state: string }) {
	const stopped = state === "stopped";
	return (
		<span
			aria-hidden="true"
			className={cn("size-2.5 shrink-0 rounded-[3px]", stopped && "border border-dashed")}
			style={stopped ? { borderColor: segmentColor(state) } : { background: segmentColor(state) }}
		/>
	);
}

const tone = (value: string) => ({ "--c": value }) as CSSProperties;

/** «+27 min sobre lo estimado» / «9 min menos de lo estimado», counted against the work as it runs. */
function EstimateLine({ estimate, base, rate, since }: { estimate: number | null; base: number; rate: number; since: number }) {
	const { t } = useTranslation();
	const work = useLiveSeconds(base, rate, since);
	if (estimate === null) return <span className="text-control text-muted-foreground">{t("workflow.time.noEstimate")}</span>;
	const diff = Math.round(work) - estimate;
	return (
		<>
			<span className="text-control text-muted-foreground">{t("workflow.time.estimated", { duration: formatSeconds(estimate) })}</span>
			<span className="rounded-full bg-[color-mix(in_srgb,var(--c)_14%,transparent)] px-[9px] py-0.5 text-xs font-medium text-(--c)" data-testid="estimate-diff" style={tone(diff > 0 ? "var(--sb-amber)" : "var(--sb-green)")}>
				{diff > 0 ? t("workflow.time.over", { duration: formatSeconds(diff) }) : t("workflow.time.under", { duration: formatSeconds(-diff) })}
			</span>
		</>
	);
}

function ReworkLine({ base, rate, since }: { base: number; rate: number; since: number }) {
	const { t } = useTranslation();
	const seconds = useLiveSeconds(base, rate, since);
	return <p className="mt-1.5 text-control text-muted-foreground" data-testid="rework">{t(rate > 0 ? "workflow.time.reworkLive" : "workflow.time.rework", { duration: formatSeconds(seconds) })}</p>;
}

function OverrunAlert({ estimate, base, rate, since }: { estimate: number | null; base: number; rate: number; since: number }) {
	const { t } = useTranslation();
	const work = useLiveSeconds(base, rate, since);
	const values = { estimate: estimate === null ? "" : formatSeconds(estimate), work: formatSeconds(work) };
	return (
		<PanelSection className="flex items-start gap-2.5 bg-[color-mix(in_srgb,var(--sb-amber)_10%,var(--sb-card))]" data-testid="time-overrun" role="status">
			<TriangleAlert aria-hidden="true" className="mt-0.5 size-4 shrink-0 text-(--sb-amber)" />
			<p>{t(estimate === null ? "workflow.time.overrunNoEstimate" : "workflow.time.overrun", values)}</p>
		</PanelSection>
	);
}

/** The two clocks, the estimate and the rework: the numbers a person opens this tab for. */
function TimeHero({ node, perNode, segments, since }: { node: PlanNode; perNode: { workSeconds: number; elapsedSeconds: number; reworkSeconds: number } | null; segments: readonly WorkflowSegment[]; since: number }) {
	const { t } = useTranslation();
	const rates = liveRates(segments);
	const open = openSegment(segments);
	const work = perNode?.workSeconds ?? 0;
	const elapsed = perNode?.elapsedSeconds ?? 0;
	const rework = perNode?.reworkSeconds ?? 0;
	const notStarted = work === 0 && (open?.state === "queued" || open?.state === "waiting_deps" || node.state === "queued" || node.state === "waiting_deps");
	const waitingOnDeps = (open?.state ?? node.state) === "waiting_deps";
	const reworkRate = open?.state === "fixing" ? 1 : 0;
	return (
		<PanelSection data-testid="time-hero">
			<div className="grid grid-cols-2 gap-3">
				<div className="flex flex-col gap-0.5">
					<b className="text-[26px] font-medium leading-tight tabular-nums" data-testid="work-clock">
						<LiveDuration baseSeconds={work} className="tabular-nums" deltaPerSecond={rates.work} since={since} />
					</b>
					<span className="text-control text-muted-foreground">
						{notStarted ? t("workflow.time.notStarted") : t("workflow.time.workReal")}
						{rates.work > 0 ? <> · <span className="font-medium text-(--sb-green)">{t("workflow.time.live")}</span></> : null}
						{rates.stopped ? <> · <span className="font-medium text-foreground">{t("workflow.time.stoppedNotCounted")}</span></> : null}
					</span>
				</div>
				<div className="flex flex-col gap-0.5">
					<b className="mt-[5px] text-xl font-medium leading-tight tabular-nums text-muted-foreground" data-testid="elapsed-clock">
						<LiveDuration baseSeconds={elapsed} className="tabular-nums" deltaPerSecond={rates.elapsed} since={since} />
					</b>
					<span className="text-control text-muted-foreground">
						{notStarted
							? t(waitingOnDeps ? "workflow.time.depsWaiting" : "workflow.time.queuedWaiting")
							: node.state === "integrated"
								? t("workflow.time.sinceLaunchDone")
								: t("workflow.time.sinceLaunch")}
					</span>
				</div>
			</div>
			<div className="mt-3 flex flex-wrap items-center gap-x-2.5 gap-y-1.5 border-t border-(--sb-chip) pt-2.5">
				{notStarted ? (
					<span className="text-control text-muted-foreground">{node.estimateSeconds === null ? t("workflow.time.noEstimate") : t("workflow.time.estimated", { duration: formatSeconds(node.estimateSeconds) })}</span>
				) : (
					<EstimateLine base={work} estimate={node.estimateSeconds} rate={rates.work} since={since} />
				)}
			</div>
			{rework > 0 || reworkRate > 0 ? <ReworkLine base={rework} rate={reworkRate} since={since} /> : null}
		</PanelSection>
	);
}

/** The Gantt. It ticks (and draws «ahora») only while a segment is open. */
function WorkerTimeline({ segments, node, since }: { segments: readonly WorkflowSegment[]; node: PlanNode; since: number }) {
	const { t } = useTranslation();
	const labelOf = useStateLabel();
	const timeline = useMemo(() => segmentsToTimeline(segments, node.id, labelOf), [segments, node.id, labelOf]);
	const hasOpen = timeline.items.some((item) => item.end === null);
	const tick = useLiveNow(hasOpen);
	const lastEnd = timeline.items.reduce((latest, item) => Math.max(latest, item.end ?? item.start), 0);
	const now = hasOpen ? Math.max(tick, since) : lastEnd;
	// The axis grows once a minute, not every second, so a zoom the person made does not slide under them.
	const minute = Math.floor(now / 60_000);
	const axis = useMemo(() => defaultAxis(timeline.items, (minute + 1) * 60_000), [timeline.items, minute]);
	const height = timeline.rows.length * CHART_ROW_HEIGHT + 62;
	return (
		<PanelSection data-testid="time-timeline" title={t("workflow.time.timeline")}>
			<ChartSlot errorLabel={t("workflow.time.chartError")} height={height} loadingLabel={t("workflow.time.chartLoading")}>
				<LazyTimelineChart
					ariaLabel={t("workflow.time.chartLabel", { number: node.subIssue.number })}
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
		</PanelSection>
	);
}

/** «Dónde se fue el tiempo»: one bar, and the same numbers as rows. Stopped time is listed apart and never in the percentages. */
function TimeBreakdown({ segments, since }: { segments: readonly WorkflowSegment[]; since: number }) {
	const { t } = useTranslation();
	const labelOf = useStateLabel();
	const open = openSegment(segments);
	const tick = useLiveNow(open !== null);
	const now = open ? Math.max(tick, since) : 0;
	const shares = useMemo(() => timeBreakdown(segments, now), [segments, now]);
	const counted = shares.filter((share) => share.counted);
	const stopped = shares.find((share) => !share.counted);
	const total = counted.reduce((sum, share) => sum + share.seconds, 0);
	const parts = useMemo(() => counted.map((share) => ({ color: segmentColor(share.state), id: share.state, label: labelOf(share.state), value: share.seconds })), [counted, labelOf]);
	return (
		<PanelSection data-testid="time-breakdown" title={t("workflow.time.breakdown")}>
			<ChartSlot errorLabel="" height={BAR_HEIGHT} loadingLabel="">
				<LazyStackedBarChart ariaLabel={t("workflow.time.breakdownLabel")} formatPercent={formatShare} formatValue={formatSeconds} height={BAR_HEIGHT} parts={parts} />
			</ChartSlot>
			<ul className="mt-3 flex flex-col gap-1.5 text-sm">
				{counted.map((share) => (
					<li className="grid grid-cols-[10px_minmax(0,1fr)_auto_42px] items-center gap-2" data-testid="breakdown-row" key={share.state}>
						<Swatch state={share.state} />
						<span>
							{labelOf(share.state)}
							{share.wait ? <span className="text-muted-foreground"> · {t("workflow.time.wait")}</span> : null}
						</span>
						<b className="font-medium tabular-nums">{formatSeconds(share.seconds)}</b>
						<span className="text-right text-xs tabular-nums text-muted-foreground">{total > 0 ? formatShare(share.seconds / total) : ""}</span>
					</li>
				))}
				{stopped ? (
					<li className="grid grid-cols-[10px_minmax(0,1fr)_auto_42px] items-center gap-2 text-muted-foreground" data-testid="breakdown-stopped">
						<Swatch state="stopped" />
						<span>{t("workflow.time.stoppedNotCounted")}</span>
						<b className="font-medium tabular-nums">{formatSeconds(stopped.seconds)}</b>
						<span />
					</li>
				) : null}
			</ul>
			{stopped ? <p className="mt-2 text-xs text-muted-foreground" data-testid="breakdown-stopped-legend">{t("workflow.time.stoppedLegend")}</p> : null}
		</PanelSection>
	);
}

/** «Registro de tramos»: the chart's data as a table, so nothing depends on seeing the picture. */
function SegmentLog({ segments, since }: { segments: readonly WorkflowSegment[]; since: number }) {
	const { t } = useTranslation();
	const labelOf = useStateLabel();
	const head = "px-2 pb-1.5 text-left text-xs font-medium text-muted-foreground";
	return (
		<PanelSection data-testid="time-log" title={t("workflow.time.log")}>
			<table className="w-full border-collapse text-[13.5px]">
				<caption className="sr-only">{t("workflow.time.log")}</caption>
				<thead>
					<tr>
						<th className={head} scope="col">{t("workflow.time.col.state")}</th>
						<th className={head} scope="col">{t("workflow.time.col.start")}</th>
						<th className={head} scope="col">{t("workflow.time.col.end")}</th>
						<th className={cn(head, "text-right")} scope="col">{t("workflow.time.col.duration")}</th>
					</tr>
				</thead>
				<tbody>
					{segments.map((segment) => {
						const isOpen = segment.endedAt === null;
						return (
							<tr className="border-t border-(--sb-chip)" data-segment-state={segment.state} data-testid="segment-row" key={segment.id}>
								<td className="px-2 py-1.5">
									<span className="inline-flex items-center gap-2">
										<Swatch state={segment.state} />
										{labelOf(segment.state)}
										{segmentClass(segment.state) === "stopped" ? <span className="text-xs text-muted-foreground">· {t("workflow.time.stoppedShort")}</span> : null}
									</span>
								</td>
								<td className="px-2 py-1.5 tabular-nums">{formatClockTime(segment.startedAt)}</td>
								<td className="px-2 py-1.5 tabular-nums">{segment.endedAt ? formatClockTime(segment.endedAt) : <span className="font-medium text-(--sb-green)">{t("workflow.time.now")}</span>}</td>
								<td className="px-2 py-1.5 text-right tabular-nums">
									{isOpen ? <LiveDuration baseSeconds={Math.max(0, (since - Date.parse(segment.startedAt)) / 1000)} deltaPerSecond={1} since={since} /> : formatSeconds(segmentSeconds(segment, 0))}
								</td>
							</tr>
						);
					})}
				</tbody>
			</table>
		</PanelSection>
	);
}

/**
 * Tiempo: how long the worker has really worked and how long since launch (two live clocks), what the orchestrator
 * estimated, a timeline of every segment, where the time went and the segment log. Stopped time («Detenido») is
 * drawn as a gap and never counts toward a total or a percentage.
 */
export function WorkerTimeTab({ plan, node }: { plan: WorkflowPlan; node: PlanNode }) {
	const { t } = useTranslation();
	const time = useWorkerTime(plan.id, node.id, true);
	const segments = useMemo(() => workerSegments(time.data?.segments ?? [], node.id), [time.data, node.id]);
	if (time.isPending) return <PanelSection title={t("workflow.tab.time")}><PanelEmpty>{t("workflow.time.loading")}</PanelEmpty></PanelSection>;
	if (time.isError) return <PanelSection title={t("workflow.tab.time")}><PanelEmpty>{t("workflow.time.error")}</PanelEmpty></PanelSection>;
	const since = time.dataUpdatedAt;
	const perNode = time.data.perNode;
	const work = perNode?.workSeconds ?? 0;
	return (
		<div data-testid="worker-time">
			{node.timing.overrun ? <OverrunAlert base={work} estimate={node.estimateSeconds} rate={liveRates(segments).work} since={since} /> : null}
			<TimeHero node={node} perNode={perNode} segments={segments} since={since} />
			{segments.length === 0 ? (
				<PanelSection title={t("workflow.time.timeline")}><PanelEmpty>{t("workflow.time.empty")}</PanelEmpty></PanelSection>
			) : (
				<>
					<WorkerTimeline node={node} segments={segments} since={since} />
					<TimeBreakdown segments={segments} since={since} />
					<SegmentLog segments={segments} since={since} />
				</>
			)}
		</div>
	);
}
