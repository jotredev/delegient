import { Check, CircleAlert } from "@/components/app-icons";
import { useTranslation } from "react-i18next";
import { cn } from "../../lib/utils";
import type { WorkflowReviewer } from "../../lib/workflow-graph";

// The reviewer card is narrow: the label, a +N and three chips fit on one line.
const MAX_SHOWN = 3;

type Round = WorkflowReviewer["rounds"][number];

/** One numbered chip per round, newest last; older rounds collapse into a leading +N. */
export function WorkflowRounds({ rounds }: { rounds: readonly Round[] }) {
	const { t } = useTranslation();
	if (rounds.length === 0) return null;
	const hidden = Math.max(0, rounds.length - MAX_SHOWN);
	return (
		<div className="mt-0.5 flex items-center gap-1 whitespace-nowrap text-xs text-muted-foreground">
			<span className="mr-0.5">{t("workflow.reviewer.rounds")}</span>
			{hidden > 0 ? <span className="tabular-nums">{t("workflow.reviewer.moreRounds", { count: hidden })}</span> : null}
			{rounds.slice(hidden).map((round) => {
				const label =
					round.verdict === "approved"
						? t("workflow.reviewer.pip.approved", { round: round.round })
						: round.verdict === "changes_requested"
							? t("workflow.reviewer.pip.changes", { round: round.round })
							: t("workflow.reviewer.pip.pending", { round: round.round });
				return (
					<span
						aria-label={label}
						className={cn(
							"inline-flex h-4 items-center gap-px rounded-full px-1 text-[11px] font-medium tabular-nums",
							round.verdict === "approved" ? "wf-pill wf-tone-ready" : round.verdict === "changes_requested" ? "wf-pill wf-tone-failure" : "bg-(--sb-chip)",
						)}
						data-workflow-pip={round.verdict || "pending"}
						key={round.round}
						role="img"
						title={label}
					>
						{round.round}
						{round.verdict === "approved" ? <Check aria-hidden="true" className="size-2.5" /> : null}
						{round.verdict === "changes_requested" ? <CircleAlert aria-hidden="true" className="size-2.5" /> : null}
					</span>
				);
			})}
		</div>
	);
}
