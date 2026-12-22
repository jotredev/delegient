import { agentLabel } from "@aoagents/product-ui";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { useWorkflowAgentDefaults } from "../../../hooks/useWorkflowAgentDefaults";
import type { WorkflowPlan } from "../../../hooks/useWorkflowPlanQuery";
import { resolveAgentLine } from "../../../lib/workflow-agent";
import { reviewerPillView, workerPillView } from "../../../lib/workflow-presentation";
import { formatEffortLabel } from "../../settings/EffortPicker";
import { WorkflowStatusPill } from "../WorkflowStatusPill";
import type { WorkflowSelection } from "../WorkflowMapContext";
import type { FileOpenOptions } from "../../FileContentPane";
import { PanelFrame, type PanelLayout } from "./PanelFrame";
import { WorkerActivityTab } from "./WorkerActivityTab";
import { WorkerChangesTab } from "./WorkerChangesTab";
import { WorkerGitTab } from "./WorkerGitTab";
import { WorkerHistoryTab } from "./WorkerHistoryTab";
import { WorkerInstructionsTab } from "./WorkerInstructionsTab";
import { WorkerSummaryTab } from "./WorkerSummaryTab";
import { WorkerTimeTab } from "./WorkerTimeTab";
import { WorkerTabs } from "./WorkerTabs";
import { WorkerUsageTab } from "./WorkerUsageTab";
import type { WorkerTab } from "./worker-tabs";

type PlanNode = WorkflowPlan["nodes"][number];

const role = "font-medium text-foreground";

type OpenFile = (path: string, options?: FileOpenOptions) => void;

/** What a worker's tab shows. */
function WorkerTabBody({ tab, plan, node, agent, onSelect, onOpenFile }: { tab: WorkerTab; plan: WorkflowPlan; node: PlanNode; agent: string; onSelect: (selection: WorkflowSelection) => void; onOpenFile?: OpenFile }) {
	if (tab === "summary") return <WorkerSummaryTab node={node} onSelect={onSelect} plan={plan} />;
	if (tab === "changes") return <WorkerChangesTab node={node} onOpenFile={onOpenFile} plan={plan} />;
	if (tab === "instructions") return <WorkerInstructionsTab node={node} projectId={plan.projectId} />;
	if (tab === "activity") return <WorkerActivityTab agent={agent} node={node} />;
	if (tab === "history") return <WorkerHistoryTab agent={agent} node={node} plan={plan} />;
	if (tab === "git") return <WorkerGitTab node={node} plan={plan} />;
	if (tab === "time") return <WorkerTimeTab node={node} plan={plan} />;
	return <WorkerUsageTab node={node} />;
}

/**
 * The panel of a worker card: header, the eight-tab bar and the open tab. The parent mounts it
 * with `key={node.id}`, so each node starts on Resumen and a plan refetch keeps the open tab.
 */
export function WorkerPanel({ plan, node, layout, onClose, onSelect, onOpenFile }: {
	plan: WorkflowPlan;
	node: PlanNode;
	layout: PanelLayout;
	onClose: () => void;
	onSelect: (selection: WorkflowSelection) => void;
	/** Opens a file of the worker's worktree in a centre tab. */
	onOpenFile?: OpenFile;
}) {
	const { t } = useTranslation();
	const [tab, setTab] = useState<WorkerTab>("summary");
	const agentDefaults = useWorkflowAgentDefaults(plan.projectId);

	const view = workerPillView(node);
	const worker = resolveAgentLine({ agent: node.agent, model: node.model, effort: node.effort }, agentDefaults.worker);
	const effort = worker.effort ? t("workflow.footer.reasoning", { level: formatEffortLabel(worker.effort, t).toLowerCase() }) : "";
	const reviewer = node.reviewer;
	const reviewerView = reviewer ? reviewerPillView(reviewer) : null;
	const reviewerAgent = reviewer ? resolveAgentLine({ agent: reviewer.agent, model: "", effort: "" }, agentDefaults.reviewer).agent : "";
	return (
		<PanelFrame
			chips={<WorkflowStatusPill label={t(view.labelKey)} view={view} />}
			eyebrow={`#${node.subIssue.number} · ${t("workflow.role.worker")}`}
			fill={tab === "changes"}
			layout={layout}
			meta={
				<>
					<span>
						<span className={role}>{t("workflow.role.worker")}</span>
						{worker.agent ? ` · ${agentLabel(worker.agent)}` : null}
						{worker.model ? (
							<>
								{" · "}
								<span className="font-mono text-xs">{worker.model}</span>
							</>
						) : null}
						{effort ? ` · ${effort}` : null}
					</span>
					{reviewer && reviewerView ? (
						<span>
							<span className={role}>{t("workflow.role.reviewer")}</span>
							{reviewerAgent ? ` · ${agentLabel(reviewerAgent)}` : null}
							{" · "}
							<span className={`wf-tone-${reviewerView.tone} text-(--wf-tone)`}>{t(reviewerView.labelKey)}</span>
						</span>
					) : null}
				</>
			}
			onClose={onClose}
			tabs={<WorkerTabs onValueChange={setTab} value={tab} />}
			title={node.subIssue.title}
		>
			<WorkerTabBody agent={worker.agent} node={node} onOpenFile={onOpenFile} onSelect={onSelect} plan={plan} tab={tab} />
		</PanelFrame>
	);
}
