import { agentLabel } from "@aoagents/product-ui";
import { useTranslation } from "react-i18next";
import { useWorkflowPlanTime } from "../../../hooks/useWorkflowPanelData";
import type { WorkflowPlan } from "../../../hooks/useWorkflowPlanQuery";
import { mapId } from "../../../lib/workflow-graph";
import { subIssueNodes } from "../../../lib/workflow-panel-model";
import { reviewerStateView, toneClass, workerStateView } from "../../../lib/workflow-presentation";
import { workClock } from "../../../lib/workflow-time-model";
import { Pressable } from "../../ui/pressable";
import { WorkflowStatusPill } from "../WorkflowStatusPill";
import type { WorkflowSelection } from "../WorkflowMapContext";
import { LiveDuration } from "./LiveDuration";
import { PanelSection } from "./PanelSection";

type PlanNode = WorkflowPlan["nodes"][number];

const role = "font-medium text-foreground";

function WorkerRow({ node, time, fallbackSince, onOpen }: { node: PlanNode; time: ReturnType<typeof useWorkflowPlanTime>["data"]; fallbackSince: number; onOpen: () => void }) {
	const { t } = useTranslation();
	const view = workerStateView(node.state);
	const clock = workClock(node, time, fallbackSince);
	const notStarted = node.state === "queued" || node.state === "waiting_deps";
	const reviewer = node.reviewer;
	const reviewerView = reviewer ? reviewerStateView(reviewer.state) : null;
	const reviewerAgent = reviewer ? reviewer.agent || reviewer.plannedAgent || "" : "";
	return (
		<li className="border-t border-(--sb-chip) first:border-t-0">
			<Pressable
				aria-label={`${t("workflow.summary.openWorker", { number: node.subIssue.number })}, ${node.subIssue.title}, ${t(view.labelKey)}`}
				className="flex w-full flex-col gap-1 rounded-md py-2.5 text-left focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring"
				data-worker-row={node.id}
				onClick={onOpen}
			>
				<span className="flex items-center gap-2">
					<WorkflowStatusPill label={t(view.labelKey)} view={view} />
					<span className="ml-auto text-control tabular-nums text-muted-foreground" data-testid="worker-row-time">
						{notStarted ? t("workflow.issue.workers.queued") : <LiveDuration baseSeconds={clock.base} deltaPerSecond={clock.rate} since={clock.since} />}
					</span>
				</span>
				<span className="[overflow-wrap:anywhere]">
					<span className="mr-1.5 font-mono text-xs text-muted-foreground">#{node.subIssue.number}</span>
					{node.subIssue.title}
				</span>
				<span className="flex flex-wrap items-center gap-x-1.5 text-control text-muted-foreground">
					<span>
						<span className={role}>{t("workflow.role.worker")}</span>
						{node.agent ? ` · ${agentLabel(node.agent)}` : null}
					</span>
					{reviewer && reviewerView ? (
						<>
							<span aria-hidden="true">·</span>
							<span>
								<span className={role}>{t("workflow.role.reviewer")}</span>
								{reviewerAgent ? ` · ${agentLabel(reviewerAgent)}` : null}
								{": "}
								<span className={`${toneClass(reviewerView.tone)} text-(--wf-tone)`}>{t(reviewerView.labelKey)}</span>
							</span>
						</>
					) : null}
				</span>
			</Pressable>
		</li>
	);
}

/**
 * Workers: every sub-issue with its state, who works it and who reviews it, and its work time (live while it works).
 * A row opens that worker. The clocks follow the plan's time read, so they agree with the Tiempo tab.
 */
export function IssueWorkersTab({ plan, onSelect }: { plan: WorkflowPlan; onSelect: (selection: WorkflowSelection) => void }) {
	const { t } = useTranslation();
	const time = useWorkflowPlanTime(plan.id, true);
	const nodes = subIssueNodes(plan);
	const since = Date.parse(plan.serverNow);
	return (
		<div data-testid="issue-workers">
			<PanelSection title={t("workflow.issue.workers.title")}>
				{nodes.length === 0 ? (
					<p className="text-control text-muted-foreground">{t("workflow.empty")}</p>
				) : (
					<ul className="flex flex-col">
						{nodes.map((node) => (
							<WorkerRow fallbackSince={since} key={node.id} node={node} onOpen={() => onSelect({ nodeId: mapId.worker(node.id) })} time={time.data} />
						))}
					</ul>
				)}
			</PanelSection>
		</div>
	);
}
