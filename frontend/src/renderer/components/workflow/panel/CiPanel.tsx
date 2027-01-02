import { useTranslation } from "react-i18next";
import type { WorkflowPlan } from "../../../hooks/useWorkflowPlanQuery";
import { summarizeChecks } from "../../../lib/workflow-panel-model";
import { ciState, ciStateView, sortChecks } from "../../../lib/workflow-ci";
import { WorkflowStatusPill } from "../WorkflowStatusPill";
import { ExternalButton } from "./ExternalButton";
import { PanelEmpty } from "./PanelEmpty";
import { PanelFrame, type PanelLayout } from "./PanelFrame";
import { PanelSection } from "./PanelSection";
import { CheckList } from "./WorkerSummaryTab";

/** The panel of the CI card: every check of the final PR's current commit, with its link. */
export function CiPanel({ plan, layout = "beside", onClose }: { plan: WorkflowPlan; layout?: PanelLayout; onClose: () => void }) {
	const { t } = useTranslation();
	const pr = plan.finalPr;
	const state = ciState(pr, Date.now());
	const { view, labelKey } = ciStateView(state);
	const checks = sortChecks(pr?.checks ?? []);
	return (
		<PanelFrame
			chips={<WorkflowStatusPill label={t(labelKey)} view={view} />}
			eyebrow={t("workflow.ci.card.name", { number: plan.issue.number })}
			layout={layout}
			meta={pr?.url ? <ExternalButton url={pr.url}>{t("workflow.panel.openOnGithub")}</ExternalButton> : null}
			onClose={onClose}
			title={t("workflow.ci.card.title")}
		>
			<div data-testid="ci-panel">
				<PanelSection title={checks.length > 0 ? t("workflow.ci.greenCount", summarizeChecks(checks)) : t(labelKey)}>
					<p className="mb-2 text-muted-foreground">{t("workflow.ci.whatBody")}</p>
					{checks.length > 0 ? <CheckList checks={checks} /> : <PanelEmpty>{t(labelKey)}</PanelEmpty>}
				</PanelSection>
			</div>
		</PanelFrame>
	);
}
