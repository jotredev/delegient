import { useTranslation } from "react-i18next";
import { QuestionMark } from "@/components/app-icons";
import type { MessageKey } from "../../i18n";
import { cn } from "../../lib/utils";
import type { IdeaStatus } from "./presentation";

export const PLAN_STATUS_LABEL: Record<IdeaStatus, MessageKey> = {
	idea: "planning.panel.planStatus.idea",
	ready: "planning.panel.planStatus.ready",
	queued: "planning.panel.planStatus.queued",
	running: "planning.panel.planStatus.running",
	paused: "planning.panel.planStatus.paused",
	done: "planning.panel.planStatus.done",
	needs_you: "planning.panel.planStatus.needsYou",
};

/** How many of the three steps are reached, and how they are painted. */
const STEPS: Record<Exclude<IdeaStatus, "needs_you">, { on: number; tone: string; hollow?: boolean; waiting?: boolean }> = {
	idea: { on: 1, tone: "bg-muted-foreground" },
	ready: { on: 2, tone: "bg-status-ready" },
	// The third step waits, outlined, until there is room to start.
	queued: { on: 2, tone: "bg-status-ready", waiting: true },
	running: { on: 2, tone: "bg-status-working" },
	// Outlined, so it differs from "ready" without colour.
	paused: { on: 2, tone: "border border-muted-foreground", hollow: true },
	done: { on: 3, tone: "bg-status-merged/70" },
};

const HEIGHTS = ["h-[5px]", "h-[9px]", "h-[14px]"];

/** A plan's state as three rising steps: the height tells how far it got. */
export function PlanSteps({ status }: { status: IdeaStatus }) {
	const { t } = useTranslation();
	return (
		<span className="inline-flex h-3.5 w-4 shrink-0 items-end justify-center gap-0.5" data-plan-status={status}>
			{status === "needs_you" ? (
				<QuestionMark aria-hidden="true" className="self-center text-status-in-review" />
			) : (
				HEIGHTS.map((height, index) => {
					const { on, tone, hollow, waiting } = STEPS[status];
					const lit = index < on;
					return (
						<span
							key={height}
							aria-hidden="true"
							data-step={lit ? (hollow ? "hollow" : "on") : waiting ? "waiting" : "off"}
							className={cn(
								"relative w-1 overflow-hidden rounded-[1px]",
								height,
								lit ? tone : waiting ? "border border-status-working" : "bg-foreground/15",
							)}
						>
							{status === "running" && index === on ? (
								// It never reaches the top: a full third step means implemented.
								<span data-step="filling" className="plan-step-filling absolute inset-0 origin-bottom bg-status-working" />
							) : null}
						</span>
					);
				})
			)}
			<span className="sr-only">{t(PLAN_STATUS_LABEL[status])}</span>
		</span>
	);
}
