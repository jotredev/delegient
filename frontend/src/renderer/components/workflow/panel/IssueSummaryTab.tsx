import { useTranslation } from "react-i18next";
import type { WorkflowPlan } from "../../../hooks/useWorkflowPlanQuery";
import type { MessageKey } from "../../../i18n/messages";
import { formatDurationSeconds } from "../../../lib/format-clock";
import { mapId } from "../../../lib/workflow-graph";
import { estimateTotal, issueTally, subIssueNodes } from "../../../lib/workflow-panel-model";
import { workerStateView } from "../../../lib/workflow-presentation";
import { cn } from "../../../lib/utils";
import { Pressable } from "../../ui/pressable";
import { WorkflowStatusPill } from "../WorkflowStatusPill";
import type { WorkflowSelection } from "../WorkflowMapContext";
import { PanelSection } from "./PanelSection";

type PlanNode = WorkflowPlan["nodes"][number];

const statusSentence: Record<WorkflowPlan["status"], MessageKey> = {
	planning: "workflow.issue.summary.planning",
	running: "workflow.issue.summary.running",
	syncing: "workflow.issue.summary.syncing",
	ready: "workflow.issue.summary.ready",
	integrated: "workflow.issue.summary.integrated",
	abandoned: "workflow.issue.summary.abandoned",
};

function SubIssueRow({ node, onOpen }: { node: PlanNode; onOpen: () => void }) {
	const { t } = useTranslation();
	const view = workerStateView(node.state);
	return (
		<li className="border-t border-(--sb-chip) first:border-t-0">
			<Pressable
				aria-label={`${t("workflow.summary.openWorker", { number: node.subIssue.number })}, ${node.subIssue.title}, ${t(view.labelKey)}`}
				className="flex w-full items-start gap-2.5 rounded-md py-2 text-left focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring"
				data-sub-issue={node.id}
				onClick={onOpen}
			>
				<span className="shrink-0 pt-px font-mono text-xs text-muted-foreground">#{node.subIssue.number}</span>
				<span className="min-w-0 flex-1 [overflow-wrap:anywhere]">{node.subIssue.title}</span>
				<span className="shrink-0">
					<WorkflowStatusPill label={t(view.labelKey)} view={view} />
				</span>
			</Pressable>
		</li>
	);
}

/** Resumen: where the plan stands, how many sub-issues are in, the estimate and a list that opens each worker. */
export function IssueSummaryTab({ plan, onSelect }: { plan: WorkflowPlan; onSelect: (selection: WorkflowSelection) => void }) {
	const { t } = useTranslation();
	const tally = issueTally(plan);
	const nodes = subIssueNodes(plan);
	const estimate = estimateTotal(plan);
	return (
		<div data-testid="issue-summary">
			<PanelSection title={t("workflow.issue.summary.status")}>
				<p data-testid="issue-status-sentence">{t(statusSentence[plan.status])}</p>
				{tally.total > 0 ? (
					<>
						<div aria-hidden="true" className="mt-3 flex h-[5px] gap-0.5 overflow-hidden rounded-full">
							{nodes.map((node) => (
								<i className={cn("flex-1", node.state === "integrated" ? "bg-(--sb-purple)" : "bg-(--sb-chip)")} key={node.id} />
							))}
						</div>
						<p className="mt-2 text-control text-muted-foreground" data-testid="issue-progress">
							{t("workflow.issue.summary.progress", { done: tally.integrated, total: tally.total })}
						</p>
					</>
				) : null}
				<dl className="mt-3 grid grid-cols-[1fr_auto] gap-x-3 gap-y-1.5 border-t border-(--sb-chip) pt-3 text-control">
					<dt className="text-muted-foreground">{t("workflow.issue.time.agents")}</dt>
					<dd className="tabular-nums">{formatDurationSeconds(plan.totals.agentWorkSeconds)}</dd>
					<dt className="text-muted-foreground">{t("workflow.issue.time.estimate")}</dt>
					<dd className="tabular-nums" data-testid="issue-estimate">{estimate === null ? t("workflow.issue.noEstimate") : formatDurationSeconds(estimate)}</dd>
				</dl>
			</PanelSection>
			<PanelSection title={t("workflow.issue.summary.subIssues")}>
				{nodes.length === 0 ? (
					<p className="text-control text-muted-foreground">{t("workflow.empty")}</p>
				) : (
					<ul className="flex flex-col">
						{nodes.map((node) => (
							<SubIssueRow key={node.id} node={node} onOpen={() => onSelect({ nodeId: mapId.worker(node.id) })} />
						))}
					</ul>
				)}
			</PanelSection>
		</div>
	);
}
