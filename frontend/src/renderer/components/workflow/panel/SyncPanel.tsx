import { useTranslation } from "react-i18next";
import type { WorkflowPlan } from "../../../hooks/useWorkflowPlanQuery";
import { formatClockTime } from "../../../lib/format-clock";
import { workerStateView, type StateView } from "../../../lib/workflow-presentation";
import { WorkflowStatusPill } from "../WorkflowStatusPill";
import { PanelFrame, type PanelLayout } from "./PanelFrame";
import { PanelSection } from "./PanelSection";

/**
 * The panel of the sync card: what it is, when it happens and how it is done (static explanations), its state, and what the
 * daemon knows about how far main is from the issue branch. When it does not say, the panel says that, never «main has not changed».
 */
export function SyncPanel({ plan, layout = "beside", onClose }: { plan: WorkflowPlan; layout?: PanelLayout; onClose: () => void }) {
	const { t } = useTranslation();
	const branch = plan.defaultBranch;
	const node = plan.nodes.find((candidate) => candidate.kind === "sync");
	// A real sync node shows its own worker state; the ghost says idle, or syncing while the plan syncs.
	let label: string;
	let view: Pick<StateView, "tone" | "glyph">;
	if (node) {
		const real = workerStateView(node.state);
		label = t(real.labelKey);
		view = real;
	} else if (plan.status === "syncing") {
		label = t("workflow.sync.syncing");
		view = { tone: "working", glyph: "spinner" };
	} else {
		label = t("workflow.sync.idle");
		view = { tone: "idle", glyph: "sync" };
	}
	const sync = plan.issue.sync;
	return (
		<PanelFrame
			chips={<WorkflowStatusPill label={label} view={view} />}
			eyebrow={t("workflow.role.orchestrator")}
			layout={layout}
			meta={<span>{t("workflow.sync.note")}</span>}
			onClose={onClose}
			title={t("workflow.sync.title")}
			width="default"
		>
			<div data-testid="sync-panel">
				<PanelSection title={t("workflow.sync.what")}>
					<p>{t("workflow.sync.whatBody", { branch })}</p>
				</PanelSection>
				<PanelSection title={t("workflow.sync.when")}>
					<p>{t("workflow.sync.whenBody", { branch })}</p>
				</PanelSection>
				<PanelSection title={t("workflow.sync.how")}>
					<p>{t("workflow.sync.howBody")}</p>
				</PanelSection>
				<PanelSection data-testid="sync-now" title={t("workflow.sync.now")}>
					{sync ? (
						<ul className="flex flex-col gap-1.5">
							<li data-testid="sync-behind">{sync.behindDefault === 0 ? t("workflow.finalPr.cond.upToDate", { branch }) : t("workflow.finalPr.cond.behind", { branch, count: sync.behindDefault })}</li>
							<li className="text-muted-foreground" data-testid="sync-last">
								{sync.lastSyncedAt ? t("workflow.sync.lastSynced", { time: formatClockTime(sync.lastSyncedAt) }) : t("workflow.sync.neverSynced")}
							</li>
						</ul>
					) : (
						<p className="text-control text-muted-foreground" data-testid="sync-behind">{t("workflow.finalPr.cond.upToDateUnknown", { branch })}</p>
					)}
				</PanelSection>
			</div>
		</PanelFrame>
	);
}
