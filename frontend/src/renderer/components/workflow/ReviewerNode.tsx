import type { NodeProps } from "@xyflow/react";
import { useId } from "react";
import { useTranslation } from "react-i18next";
import { resolveAgentLine } from "../../lib/workflow-agent";
import { reviewerFailureView } from "../../lib/workflow-panel-model";
import { reviewerCardStatus, reviewerCardView, type ReviewerCardStatus } from "../../lib/workflow-presentation";
import type { WorkflowReviewer } from "../../lib/workflow-graph";
import { Button } from "../ui/button";
import { Tooltip, TooltipContent, TooltipTrigger } from "../ui/tooltip";
import { ReviewerDenials } from "./ReviewerDenials";
import { WorkflowAgentFooter } from "./WorkflowAgentFooter";
import { useWorkflowMap, type FlowNode } from "./WorkflowMapContext";
import { WorkflowNextStep } from "./WorkflowNextStep";
import { CardTitle, handlesFor, WorkflowNodeShell } from "./WorkflowNodeShell";
import { WorkflowRounds } from "./WorkflowRounds";
import { WorkflowStatusPill } from "./WorkflowStatusPill";

/** What the card says in words when the rounds alone do not tell it. */
function reviewerNote(status: ReviewerCardStatus, rounds: WorkflowReviewer["rounds"], autoReview: boolean) {
	const last = rounds[rounds.length - 1];
	switch (status) {
		case "not_requested":
			return { key: autoReview ? "workflow.reviewer.askedByDelegient" : "workflow.reviewer.askedByYou" } as const;
		case "no_review":
			return { key: "workflow.reviewer.notReviewed" } as const;
		case "scheduled":
			return { key: "workflow.reviewer.startsSoon" } as const;
		case "cancelled":
			return { key: "workflow.reviewer.reviewCancelled" } as const;
		case "reviewing":
			// A round still open is already the blue square.
			return last && !last.verdict ? null : ({ key: "workflow.reviewer.reviewingRound", values: { round: (last?.round ?? 0) + 1 } } as const);
		case "approved":
			return last ? null : ({ key: "workflow.reviewer.verdictApproved" } as const);
		case "changes_requested":
			return last ? null : ({ key: "workflow.reviewer.verdictChanges" } as const);
		case "failed":
		case "retrying":
			return null;
	}
}

export function ReviewerNode({ id, data }: NodeProps<FlowNode>) {
	const { t } = useTranslation();
	const { orientation, agentDefaults, select, tabStopId } = useWorkflowMap();
	const nextId = useId();
	const noteId = useId();
	const deniedId = useId();
	if (data.kind !== "reviewer") return null;
	const { plan, reviewer } = data;
	const status = reviewerCardStatus(reviewer, plan.finalPr?.state);
	const view = reviewerCardView(status);
	const stuck = status === "failed";
	const retrying = status === "retrying";
	const failure = stuck || retrying ? reviewerFailureView(reviewer) : null;
	const note = reviewerNote(status, reviewer.rounds, plan.autoReview);
	const noteText = note ? t(note.key, "values" in note ? note.values : undefined) : "";
	const summary = failure
		? t("workflow.reviewer.failure.summary", { count: failure.attempts, reason: t(failure.reasonKey) })
		: t("workflow.reviewer.stuckNoReason");
	const stuckText = status === "retrying" ? `${summary} ${t("workflow.reviewer.retryingNow")}` : summary;
	const name = t("workflow.reviewer.finalTitle", { number: plan.issue.number });
	const open = () => select({ nodeId: id });
	const describedBy = [stuck || retrying ? nextId : "", failure?.denied ? deniedId : "", note ? noteId : ""].filter(Boolean).join(" ");
	return (
		<WorkflowNodeShell
			body={
				<>
					<CardTitle small>
						<Tooltip>
							<TooltipTrigger asChild>
								<span className="pointer-events-auto relative z-10 cursor-pointer" onClick={open}>
									{t("workflow.reviewer.cardTitle")}
								</span>
							</TooltipTrigger>
							<TooltipContent>{name}</TooltipContent>
						</Tooltip>
					</CardTitle>
					<WorkflowRounds
						correction={{ round: reviewer.correctionRound ?? 0, limit: reviewer.correctionLimit ?? 0 }}
						onOpen={open}
						rounds={reviewer.rounds}
						running={status === "reviewing"}
					/>
					{note ? (
						<div className="break-words text-xs text-muted-foreground" data-workflow-reviewer-note="" id={noteId}>
							{noteText}
						</div>
					) : null}
					{stuck || retrying ? <WorkflowNextStep id={nextId} onOpen={open} text={stuckText} tone={retrying ? "in-review" : "needs-you"} /> : null}
					{failure?.denied ? <ReviewerDenials className="text-xs text-muted-foreground" compact denied={failure.denied} id={deniedId} /> : null}
					{stuck ? (
						// Above the card's overlay button, a sibling of it and never inside.
						<Button
							className="pointer-events-auto relative z-10 mt-1 self-start bg-(--sb-amber) font-semibold text-(--sb-card) hover:bg-(--sb-amber) hover:text-(--sb-card) hover:opacity-90 focus-visible:bg-(--sb-amber) active:bg-(--sb-amber)"
							onClick={open}
							size="xs"
							tabIndex={tabStopId === id ? 0 : -1}
							type="button"
							variant="ghost"
						>
							{t("workflow.reviewer.seeWhatHappened")}
						</Button>
					) : null}
				</>
			}
			compact
			describedBy={describedBy || undefined}
			footer={
				<WorkflowAgentFooter
					id={id}
					letter="R"
					role={t("workflow.role.reviewer")}
					showModel={false}
					spec={resolveAgentLine({ agent: reviewer.agent, model: "", effort: "" }, agentDefaults.reviewer)}
				/>
			}
			handles={handlesFor("reviewer", orientation)}
			id={id}
			kind="reviewer"
			needsYou={view.needsYou}
			label={`${name}, ${t(view.labelKey)}`}
			top={<WorkflowStatusPill label={t(view.labelKey)} view={view} />}
		/>
	);
}
