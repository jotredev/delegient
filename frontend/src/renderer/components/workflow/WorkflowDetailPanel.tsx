import { useTranslation } from "react-i18next";
import type { WorkflowPlan } from "../../hooks/useWorkflowPlanQuery";
import { mapId } from "../../lib/workflow-graph";
import { CloseButton } from "../ui/close-button";
import { Tooltip, TooltipContent, TooltipTrigger } from "../ui/tooltip";
import type { WorkflowSelection } from "./WorkflowMapContext";

export type WorkflowDetailPanelProps = {
	plan: WorkflowPlan;
	selection: NonNullable<WorkflowSelection>;
	onClose: () => void;
	onSelect: (selection: WorkflowSelection) => void;
};

/** Title of the selected node, or null when the plan no longer has it. */
export function useSelectedNodeTitle(plan: WorkflowPlan, nodeId: string): string | null {
	const { t } = useTranslation();
	if (nodeId === mapId.issue) return `#${plan.issue.number} ${plan.issue.title}`;
	if (nodeId === mapId.final) return t("workflow.final.title", { branch: plan.defaultBranch });
	if (nodeId === mapId.sync) return t("workflow.sync.title");
	if (nodeId === mapId.end) return t(plan.status === "integrated" ? "workflow.end.done" : "workflow.end.pending");
	for (const node of plan.nodes) {
		if (nodeId === mapId.worker(node.id)) return `#${node.subIssue.number} ${node.subIssue.title}`;
		if (nodeId === mapId.reviewer(node.id)) return t("workflow.reviewer.title", { number: node.subIssue.number });
	}
	return null;
}

/** #34 replaces the body of this component. Keep the props stable. */
export function WorkflowDetailPanel({ plan, selection, onClose }: WorkflowDetailPanelProps) {
	const { t } = useTranslation();
	const title = useSelectedNodeTitle(plan, selection.nodeId);
	return (
		<aside
			aria-label={t("workflow.detail.title")}
			className="flex min-h-0 flex-col gap-2 overflow-hidden rounded-[18px] bg-(--sb-lane) p-4"
			data-testid="workflow-detail-panel"
		>
			<div className="flex items-start gap-2">
				<h2 className="min-w-0 flex-1 text-lg font-medium leading-snug">{title}</h2>
				<Tooltip>
					<TooltipTrigger asChild>
						<CloseButton aria-label={t("workflow.detail.close")} onClick={onClose} size="icon-sm" />
					</TooltipTrigger>
					<TooltipContent>{t("workflow.detail.close")}</TooltipContent>
				</Tooltip>
			</div>
			<p className="text-control text-muted-foreground">{t("workflow.detail.pending")}</p>
		</aside>
	);
}
