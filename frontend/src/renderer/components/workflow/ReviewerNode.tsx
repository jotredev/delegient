import type { NodeProps } from "@xyflow/react";
import { useId } from "react";
import { useTranslation } from "react-i18next";
import { resolveAgentLine } from "../../lib/workflow-agent";
import { reviewerFailureView } from "../../lib/workflow-panel-model";
import { isReturned, reviewerPillView } from "../../lib/workflow-presentation";
import { ReviewerDenials } from "./ReviewerDenials";
import { WorkflowAgentFooter } from "./WorkflowAgentFooter";
import { useWorkflowMap, type FlowNode } from "./WorkflowMapContext";
import { CardTitle, handlesFor, WorkflowNodeShell } from "./WorkflowNodeShell";
import { WorkflowRounds } from "./WorkflowRounds";
import { WorkflowStatusPill } from "./WorkflowStatusPill";

const SHORT_COMMIT = 7;

export function ReviewerNode({ id, data }: NodeProps<FlowNode>) {
	const { t } = useTranslation();
	const { orientation, agentDefaults } = useWorkflowMap();
	const deniedId = useId();
	if (data.kind !== "reviewer") return null;
	const { node, reviewer } = data;
	const view = reviewerPillView(reviewer);
	const last = reviewer.rounds[reviewer.rounds.length - 1];
	const returned = isReturned(node, reviewer);
	const failure = reviewerFailureView(reviewer);
	return (
		<WorkflowNodeShell
			body={
				<>
					<CardTitle small>{t("workflow.reviewer.title", { number: node.subIssue.number })}</CardTitle>
					<div className="text-xs text-muted-foreground">
						{last ? (
							<span className="tabular-nums">
								{t("workflow.reviewer.roundCommit", { round: last.round, commit: last.commit.slice(0, SHORT_COMMIT) })}
							</span>
						) : failure ? (
							t("workflow.reviewer.attemptsNoVerdict", { count: failure.attempts })
						) : (
							t("workflow.reviewer.startsOnPr")
						)}
					</div>
					{/* Clamped to keep the map's rows apart; the panel the card opens shows it whole. */}
					{failure?.denied ? <ReviewerDenials className="line-clamp-4 text-xs text-muted-foreground" denied={failure.denied} id={deniedId} /> : null}
					<WorkflowRounds rounds={reviewer.rounds} />
				</>
			}
			compact
			describedBy={failure?.denied ? deniedId : undefined}
			footer={
				<WorkflowAgentFooter
					id={id}
					letter="R"
					role={t("workflow.role.reviewer")}
					spec={resolveAgentLine({ agent: reviewer.agent, model: "", effort: "" }, agentDefaults.reviewer)}
				/>
			}
			handles={handlesFor("reviewer", orientation, { returnHandle: returned ? "out" : undefined })}
			id={id}
			kind="reviewer"
			needsYou={view.needsYou}
			label={`${t("workflow.reviewer.title", { number: node.subIssue.number })}, ${t(view.labelKey)}`}
			top={<WorkflowStatusPill label={t(view.labelKey)} view={view} />}
		/>
	);
}
