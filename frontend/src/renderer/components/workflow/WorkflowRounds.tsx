import { useTranslation } from "react-i18next";
import { cn } from "../../lib/utils";
import type { WorkflowReviewer } from "../../lib/workflow-graph";
import { NODE_WIDTH } from "../../lib/workflow-layout";
import { Tooltip, TooltipContent, TooltipTrigger } from "../ui/tooltip";

const SHORT_COMMIT = 7;
const CARD_PADDING = 24;
const SQUARE = 20;
const GAP = 4;
// Room for «round 12 · 1234567» beside the squares; a longer translation wraps below them.
const LABEL_WIDTH = 106;
const FITTING = Math.floor((NODE_WIDTH.reviewer - CARD_PADDING - LABEL_WIDTH + GAP) / (SQUARE + GAP));

type Round = WorkflowReviewer["rounds"][number];

/**
 * One numbered square per round, newest last, and the newest round's commit beside them. Rounds
 * that do not fit collapse into a leading +N, listed in its tooltip.
 */
export function WorkflowRounds({ rounds, running, onOpen }: { rounds: readonly Round[]; running: boolean; onOpen: () => void }) {
	const { t } = useTranslation();
	const last = rounds[rounds.length - 1];
	if (!last) return null;
	const describe = (round: Round) =>
		round.verdict === "approved"
			? t("workflow.reviewer.pip.approved", { round: round.round })
			: round.verdict === "changes_requested"
				? t("workflow.reviewer.pip.changes", { round: round.round })
				: t("workflow.reviewer.pip.pending", { round: round.round });
	// The +N takes the place of one square.
	const hidden = rounds.length > FITTING ? rounds.length - (FITTING - 1) : 0;
	const earlier = rounds.slice(0, hidden).map(describe);
	return (
		// The card ignores the pointer outside its controls; the titles and the tooltip need it.
		<div className="pointer-events-auto relative z-10 flex cursor-pointer flex-wrap items-center gap-1 text-xs text-muted-foreground" data-workflow-rounds="" onClick={onOpen}>
			{hidden > 0 ? (
				<Tooltip>
					<TooltipTrigger asChild>
						<span aria-label={earlier.join(", ")} className="tabular-nums" data-workflow-more-rounds="" role="img">
							{t("workflow.reviewer.moreRounds", { count: hidden })}
						</span>
					</TooltipTrigger>
					<TooltipContent className="max-w-72 whitespace-pre-line">{earlier.join("\n")}</TooltipContent>
				</Tooltip>
			) : null}
			{rounds.slice(hidden).map((round) => {
				const current = running && round === last && !round.verdict;
				const label = describe(round);
				return (
					<span
						aria-label={label}
						className={cn(
							"grid size-5 flex-none place-items-center rounded-md text-[11px] font-semibold tabular-nums",
							round.verdict === "approved"
								? "wf-pill wf-tone-ready"
								: round.verdict === "changes_requested"
									? "wf-pill wf-tone-failure"
									: current
										? "wf-pill wf-tone-working outline-[1.5px] -outline-offset-[1.5px] outline-current outline-solid"
										: "bg-(--sb-chip)",
						)}
						data-workflow-pip={round.verdict || (current ? "running" : "pending")}
						key={round.round}
						role="img"
						title={label}
					>
						{round.round}
					</span>
				);
			})}
			<span className="ml-1 whitespace-nowrap tabular-nums">
				{t("workflow.reviewer.roundLabel", { round: last.round, commit: last.commit.slice(0, SHORT_COMMIT) })}
			</span>
		</div>
	);
}
