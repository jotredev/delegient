import { useTranslation } from "react-i18next";
import { cn } from "../../lib/utils";
import type { LineComment } from "../../lib/workflow-panel-model";

/**
 * A reviewer's comment: who, which round when known, resolved or not, and the text. Flat, no outline.
 * The `--sb-*` tokens only exist inside the workflow surfaces, so each falls back to the app's own.
 */
export function ReviewerCommentBox({ comment, reviewerAgent }: { comment: LineComment; reviewerAgent: string }) {
	const { t } = useTranslation();
	const who = comment.round === null
		? t("workflow.changes.reviewerComment", { agent: reviewerAgent })
		: t("workflow.changes.reviewerCommentRound", { agent: reviewerAgent, round: comment.round });
	return (
		<div className="rounded-[10px] bg-(--sb-card,var(--color-card)) px-3 py-2.5 font-sans text-[13px] leading-normal whitespace-normal text-foreground" data-testid="reviewer-comment">
			<div className="mb-1.5 flex flex-wrap items-center gap-x-2 gap-y-1">
				<b className="font-medium">{who}</b>
				<span className={cn("rounded-[5px] px-1.5 py-px text-[11px] font-medium", comment.resolved
					? "bg-(--sb-green-bg,color-mix(in_srgb,var(--color-success)_12%,transparent)) text-(--sb-green,var(--color-success))"
					: "bg-(--sb-coral-bg,color-mix(in_srgb,var(--color-destructive)_10%,transparent)) text-(--sb-coral,var(--color-destructive))")}>
					{t(comment.resolved ? "workflow.changes.commentResolved" : "workflow.changes.commentOpen")}
				</span>
			</div>
			<p className="[overflow-wrap:anywhere]">{comment.body}</p>
		</div>
	);
}
