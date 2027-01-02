import { useTranslation } from "react-i18next";
import type { WorkflowPlan } from "../../hooks/useWorkflowPlanQuery";
import { mapId } from "../../lib/workflow-graph";
import { CloseButton } from "../ui/close-button";
import { Tooltip, TooltipContent, TooltipTrigger } from "../ui/tooltip";
import type { WorkflowSelection } from "./WorkflowMapContext";
import type { PanelLayout } from "./panel/PanelFrame";
import { CiPanel } from "./panel/CiPanel";
import { EndPanel } from "./panel/EndPanel";
import { FinalPrPanel } from "./panel/FinalPrPanel";
import { IssuePanel } from "./panel/IssuePanel";
import { ReviewerPanel } from "./panel/ReviewerPanel";
import { SyncPanel } from "./panel/SyncPanel";
import { WorkerPanel } from "./panel/WorkerPanel";
import type { FileOpenOptions } from "../FileContentPane";

export type WorkflowDetailPanelProps = {
	plan: WorkflowPlan;
	selection: NonNullable<WorkflowSelection>;
	onClose: () => void;
	onSelect: (selection: WorkflowSelection) => void;
	/** How the tab lays the panel out; defaults to beside the map. */
	layout?: PanelLayout;
	/** Opens a worker's file in a centre tab. */
	onOpenFile?: (path: string, options?: FileOpenOptions) => void;
};

/** Title of the selected node, or null when the plan no longer has it. */
export function useSelectedNodeTitle(plan: WorkflowPlan, nodeId: string): string | null {
	const { t } = useTranslation();
	if (nodeId === mapId.issue) return `#${plan.issue.number} ${plan.issue.title}`;
	if (nodeId === mapId.final) return t("workflow.final.title", { branch: plan.defaultBranch });
	if (nodeId === mapId.review) return t("workflow.reviewer.finalTitle", { number: plan.issue.number });
	if (nodeId === mapId.ci) return t("workflow.ci.card.name", { number: plan.issue.number });
	if (nodeId === mapId.sync) return t("workflow.sync.title");
	if (nodeId === mapId.end) return t(plan.status === "integrated" ? "workflow.end.done" : "workflow.end.pending");
	for (const node of plan.nodes) {
		if (nodeId === mapId.worker(node.id)) return `#${node.subIssue.number} ${node.subIssue.title}`;
	}
	return null;
}

/** The side panel of the selected card: a router over the per-node panels. */
export function WorkflowDetailPanel({ plan, selection, onClose, onSelect, onOpenFile, layout = "beside" }: WorkflowDetailPanelProps) {
	if (selection.nodeId === mapId.issue) {
		return <IssuePanel layout={layout} nonce={selection} onClose={onClose} onSelect={onSelect} plan={plan} section={selection.section} />;
	}
	if (selection.nodeId === mapId.final) return <FinalPrPanel layout={layout} onClose={onClose} onSelect={onSelect} plan={plan} />;
	if (selection.nodeId === mapId.review) return <ReviewerPanel layout={layout} onClose={onClose} onSelect={onSelect} plan={plan} />;
	if (selection.nodeId === mapId.ci) return <CiPanel layout={layout} onClose={onClose} plan={plan} />;
	if (selection.nodeId === mapId.sync) return <SyncPanel layout={layout} onClose={onClose} plan={plan} />;
	if (selection.nodeId === mapId.end) return <EndPanel layout={layout} onClose={onClose} onSelect={onSelect} plan={plan} />;
	const worker = plan.nodes.find((node) => selection.nodeId === mapId.worker(node.id));
	if (worker) {
		return <WorkerPanel key={worker.id} layout={layout} node={worker} onClose={onClose} onOpenFile={onOpenFile} onSelect={onSelect} plan={plan} />;
	}
	return <PendingPanel onClose={onClose} plan={plan} selection={selection} />;
}

/** A card the plan no longer has (the tab drops such a selection at once): a title and the old placeholder, never a blank panel. */
function PendingPanel({ plan, selection, onClose }: Pick<WorkflowDetailPanelProps, "plan" | "selection" | "onClose">) {
	const { t } = useTranslation();
	const title = useSelectedNodeTitle(plan, selection.nodeId);
	return (
		<aside
			aria-label={t("workflow.detail.title")}
			className="workflow-map flex min-h-0 flex-col gap-2 overflow-hidden rounded-[18px] bg-(--sb-lane) p-4"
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
