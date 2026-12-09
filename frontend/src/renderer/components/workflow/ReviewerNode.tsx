import type { NodeProps } from "@xyflow/react";
import { agentLabel } from "@aoagents/product-ui";
import { useTranslation } from "react-i18next";
import { reviewerStateView } from "../../lib/workflow-presentation";
import { AgentAvatar } from "../AgentAvatar";
import { useWorkflowMap, type FlowNode } from "./WorkflowMapContext";
import { CardTitle, handlesFor, LetterAvatar, WorkflowNodeShell } from "./WorkflowNodeShell";
import { WorkflowStatusPill } from "./WorkflowStatusPill";

const SHORT_COMMIT = 7;

export function ReviewerNode({ id, data }: NodeProps<FlowNode>) {
	const { t } = useTranslation();
	const { orientation } = useWorkflowMap();
	if (data.kind !== "reviewer") return null;
	const { node, reviewer } = data;
	const view = reviewerStateView(reviewer.state);
	const last = reviewer.rounds[reviewer.rounds.length - 1];
	const returned = reviewer.state === "changes_requested" && (node.state === "fixing" || node.state === "working");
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
						) : (
							t("workflow.reviewer.startsOnPr")
						)}
					</div>
					{reviewer.rounds.length > 0 ? (
						<div className="mt-0.5 flex items-center gap-[5px] text-xs text-muted-foreground">
							<span className="mr-0.5">{t("workflow.reviewer.rounds")}</span>
							{reviewer.rounds.map((round) => {
								const title =
									round.verdict === "approved"
										? t("workflow.reviewer.pip.approved", { round: round.round })
										: round.verdict === "changes_requested"
											? t("workflow.reviewer.pip.changes", { round: round.round })
											: t("workflow.reviewer.pip.pending", { round: round.round });
								return (
									<i
										className={
											round.verdict === "approved"
												? "size-2 rounded-full border-[1.5px] border-(--sb-green) bg-(--sb-green)"
												: round.verdict === "changes_requested"
													? "size-2 rounded-full border-[1.5px] border-(--sb-coral) bg-(--sb-coral)"
													: "size-2 rounded-full border-[1.5px] border-border-strong"
										}
										data-workflow-pip={round.verdict || "pending"}
										key={round.round}
										title={title}
									/>
								);
							})}
						</div>
					) : null}
				</>
			}
			compact
			footer={
				<>
					{reviewer.agent ? <AgentAvatar className="size-[18px]" decorative provider={reviewer.agent} /> : <LetterAvatar letter="R" />}
					<span className="truncate">
						<span className="font-medium text-foreground">{t("workflow.role.reviewer")}</span>
						{reviewer.agent ? ` · ${agentLabel(reviewer.agent)}` : null}
					</span>
				</>
			}
			handles={handlesFor("reviewer", orientation, { returnHandle: returned ? "out" : undefined })}
			id={id}
			kind="reviewer"
			label={`${t("workflow.reviewer.title", { number: node.subIssue.number })}, ${t(view.labelKey)}`}
			top={<WorkflowStatusPill label={t(view.labelKey)} view={view} />}
		/>
	);
}
