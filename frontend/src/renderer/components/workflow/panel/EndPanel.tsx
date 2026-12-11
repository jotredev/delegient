import { Trans, useTranslation } from "react-i18next";
import type { WorkflowPlan } from "../../../hooks/useWorkflowPlanQuery";
import { formatTimeCompact } from "../../../lib/format-time";
import { mapId } from "../../../lib/workflow-graph";
import { subIssueNodes } from "../../../lib/workflow-panel-model";
import { Pressable } from "../../ui/pressable";
import { WorkflowStatusPill } from "../WorkflowStatusPill";
import type { WorkflowSelection } from "../WorkflowMapContext";
import { ChecklistRow } from "./ChecklistRow";
import { PanelFrame, type PanelLayout } from "./PanelFrame";
import { PanelSection } from "./PanelSection";

/**
 * The panel of the end point: what it takes to be integrated (it is the person who does it), a way back to the final PR and what
 * happens on integration. The final PR is said to «reference» the issues, not to close them: the daemon does not know its body.
 */
export function EndPanel({ plan, layout = "beside", onClose, onSelect }: {
	plan: WorkflowPlan;
	layout?: PanelLayout;
	onClose: () => void;
	onSelect: (selection: WorkflowSelection) => void;
}) {
	const { t, i18n } = useTranslation();
	const done = plan.status === "integrated";
	const branch = plan.defaultBranch;
	const number = plan.finalPr?.number;
	const refs = [plan.issue.number, ...subIssueNodes(plan).map((node) => node.subIssue.number)].map((n) => `#${n}`);
	const list = new Intl.ListFormat(i18n.language, { style: "long", type: "conjunction" }).format(refs);
	const state = done ? "ok" : "wait";
	const go = (
		<Pressable
			className="rounded-sm font-medium underline underline-offset-2 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring"
			data-go-final=""
			onClick={() => onSelect({ nodeId: mapId.final })}
		/>
	);
	return (
		<PanelFrame
			chips={<WorkflowStatusPill label={t(done ? "workflow.end.done" : "workflow.end.pending")} view={done ? { tone: "merged", glyph: "merge" } : { tone: "idle", glyph: "queue" }} />}
			eyebrow={t("workflow.end.finalLabel")}
			layout={layout}
			meta={<span>{done ? t("workflow.end.panel.done", { time: plan.finishedAt ? formatTimeCompact(plan.finishedAt, { now: Date.parse(plan.serverNow) }) : "" }) : t("workflow.end.panel.pending")}</span>}
			onClose={onClose}
			title={t("workflow.end.heading", { branch })}
			width="default"
		>
			<div data-testid="end-panel">
				<PanelSection>
					<p data-testid="end-final-pr">
						{number === undefined ? (
							<Trans components={{ go }} i18nKey="workflow.end.seeFinalPrNone" t={t} />
						) : (
							<Trans components={{ go }} i18nKey={done ? "workflow.end.seeFinalPrDone" : "workflow.end.seeFinalPr"} t={t} values={{ number }} />
						)}
					</p>
				</PanelSection>
				<PanelSection title={t("workflow.end.whatHappens")}>
					<ul className="flex flex-col gap-1.5" data-testid="end-happens">
						<ChecklistRow state={state}>{t("workflow.end.refs", { list })}</ChecklistRow>
						<ChecklistRow state={state}>{t("workflow.end.dot")}</ChecklistRow>
					</ul>
				</PanelSection>
			</div>
		</PanelFrame>
	);
}
