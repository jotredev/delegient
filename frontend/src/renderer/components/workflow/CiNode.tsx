import type { NodeProps } from "@xyflow/react";
import { useId } from "react";
import { useTranslation } from "react-i18next";
import { summarizeChecks } from "../../lib/workflow-panel-model";
import { CI_CARD_CHECKS, ciState, ciStateView, sortChecks } from "../../lib/workflow-ci";
import { CheckStatusIcon, checkStatusKey } from "./panel/WorkerSummaryTab";
import { useWorkflowMap, type FlowNode } from "./WorkflowMapContext";
import { CardTitle, handlesFor, WorkflowNodeShell } from "./WorkflowNodeShell";
import { WorkflowStatusPill } from "./WorkflowStatusPill";

/** The CI of the final PR, beside its review: both run at once. */
export function CiNode({ id, data }: NodeProps<FlowNode>) {
	const { t } = useTranslation();
	const { orientation, now } = useWorkflowMap();
	const summaryId = useId();
	if (data.kind !== "ci") return null;
	const { plan } = data;
	const state = ciState(plan.finalPr, now);
	const { view, labelKey } = ciStateView(state);
	const checks = sortChecks(plan.finalPr?.checks ?? []);
	const shown = checks.slice(0, CI_CARD_CHECKS);
	const summary = checks.length > 0 ? t("workflow.ci.greenCount", summarizeChecks(checks)) : "";
	const name = t("workflow.ci.card.name", { number: plan.issue.number });
	return (
		<WorkflowNodeShell
			body={
				<>
					<CardTitle small>{t("workflow.ci.card.title")}</CardTitle>
					{summary ? (
						<div className="text-xs text-muted-foreground tabular-nums" id={summaryId}>
							{summary}
						</div>
					) : null}
					{shown.length > 0 ? (
						<ul className="flex flex-col gap-1" data-workflow-checks="">
							{shown.map((check) => (
								<li className="flex items-center gap-1.5" data-check-status={check.status} key={check.name}>
									<CheckStatusIcon className="mt-0" status={check.status} />
									<span className="min-w-0 flex-1 truncate font-mono text-[11px]" title={check.name}>
										{check.name}
									</span>
									<span className="sr-only">{t(checkStatusKey[check.status])}</span>
								</li>
							))}
						</ul>
					) : null}
					{checks.length > shown.length ? (
						<div className="text-xs text-muted-foreground">{t("workflow.ci.card.more", { hidden: checks.length - shown.length })}</div>
					) : null}
				</>
			}
			compact
			describedBy={summary ? summaryId : undefined}
			handles={handlesFor("ci", orientation)}
			id={id}
			kind="ci"
			label={`${name}, ${t(labelKey)}`}
			top={<WorkflowStatusPill label={t(labelKey)} view={view} />}
		/>
	);
}
