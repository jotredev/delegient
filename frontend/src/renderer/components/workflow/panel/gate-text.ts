import { useTranslation } from "react-i18next";
import type { MessageKey } from "../../../i18n/messages";
import { integrationGate, type GateCondition, type IntegrationGate } from "../../../lib/workflow-panel-model";
import type { WorkflowPlan } from "../../../hooks/useWorkflowPlanQuery";

type PlanNode = WorkflowPlan["nodes"][number];

export const conditionKey: Record<GateCondition["id"], MessageKey> = {
	ci: "workflow.gate.cond.ci",
	review: "workflow.gate.cond.review",
	conflicts: "workflow.gate.cond.conflicts",
	checksRan: "workflow.gate.cond.checksRan",
};

export type GateText = { gate: IntegrationGate; head: string; why: string; tone: "good" | "bad" | undefined };

/** The answer to «can it be integrated into the issue branch?» in words, shared by Resumen and Git. */
export function useGateText(node: PlanNode): GateText {
	const { t, i18n } = useTranslation();
	const gate = integrationGate(node);
	const integrated = node.state === "integrated";
	const tone = integrated || gate.verdict === "yes" ? "good" : gate.verdict === "noPr" ? undefined : "bad";
	const head = integrated
		? t("workflow.gate.integrated")
		: t(gate.verdict === "yes" ? "workflow.gate.yes" : gate.verdict === "no" ? "workflow.gate.no" : "workflow.gate.notYet");
	const missing = new Intl.ListFormat(i18n.language, { style: "long", type: "conjunction" }).format(gate.missing.map((id) => t(conditionKey[id]).toLowerCase()));
	const why = integrated
		? t("workflow.gate.why.integrated")
		: gate.verdict === "noPr"
			? t("workflow.gate.noPr")
			: gate.verdict === "yes"
				? t("workflow.gate.why.ready")
				: gate.verdict === "no"
					? t("workflow.gate.why.conflicts")
					: t("workflow.gate.why.missing", { missing });
	return { gate, head, why, tone };
}
