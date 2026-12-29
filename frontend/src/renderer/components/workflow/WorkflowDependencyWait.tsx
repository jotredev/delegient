import { Check, CircleAlert } from "@/components/app-icons";
import { getDisplayStatusPresentation } from "@aoagents/product-ui";
import { useTranslation } from "react-i18next";
import { cn } from "../../lib/utils";
import type { WaitingChip } from "../../lib/workflow-graph";
import { toneClass, workerPillView, type NodeTone, type StateView } from "../../lib/workflow-presentation";
import { Tooltip, TooltipContent, TooltipTrigger } from "../ui/tooltip";

/**
 * Green: ready or integrated. Amber: it has a problem or needs the person. Blue: in progress.
 * Muted: not started. A failed review reads as a problem even though its own card says it waits.
 */
function chipTone(chip: WaitingChip, view: StateView): NodeTone {
	if (chip.integrated || view.tone === "ready" || view.tone === "merged") return "ready";
	const own = getDisplayStatusPresentation(chip.displayStatus || undefined);
	if (view.needsYou || view.tone === "failure" || own?.needsYou) return "needs-you";
	return chip.state === "waiting_deps" || chip.state === "queued" ? "idle" : "working";
}

function DependencyChip({ chip, started, onOpen, tabbable }: { chip: WaitingChip; started: boolean; onOpen: (mapId: string) => void; tabbable: boolean }) {
	const { t } = useTranslation();
	const view = workerPillView({ state: chip.state, displayStatus: chip.displayStatus });
	const tone = chipTone(chip, view);
	const tip = chip.integrated
		? t("workflow.wait.chipTipDone", { number: chip.number })
		: t("workflow.wait.chipTipPending", { number: chip.number, state: t(view.labelKey) });
	return (
		<Tooltip>
			<TooltipTrigger asChild>
				<button
					aria-label={tip}
					className={cn(
						"pointer-events-auto relative z-10 inline-flex max-w-full cursor-pointer items-center gap-1 rounded-md px-1.5 py-px text-xs text-(--wf-tone) focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring",
						"bg-[color-mix(in_srgb,var(--wf-tone)_13%,transparent)]",
						toneClass(tone),
					)}
					data-tone={tone}
					data-workflow-chip={chip.mapId}
					tabIndex={tabbable ? 0 : -1}
					onClick={(event) => {
						event.stopPropagation();
						onOpen(chip.mapId);
					}}
					type="button"
				>
					{/* The shape repeats the colour; a started card only names what it came after. */}
					{started ? null : tone === "ready" ? (
						<Check aria-hidden="true" className="size-[11px] shrink-0" />
					) : tone === "needs-you" ? (
						<CircleAlert aria-hidden="true" className="size-[11px] shrink-0" />
					) : null}
					<span className="font-medium">#{chip.number}</span>
				</button>
			</TooltipTrigger>
			<TooltipContent>{tip}</TooltipContent>
		</Tooltip>
	);
}

/**
 * What a worker waits on, inside its own card: one wrapping row of small chips, «Waits for» while
 * something is pending and «Started after» once every dependency is integrated.
 */
export function WorkflowDependencyWait({ chips, onOpen, tabbable = true }: { chips: WaitingChip[]; onOpen: (mapId: string) => void; tabbable?: boolean }) {
	const { t } = useTranslation();
	if (chips.length === 0) return null;
	const started = chips.every((chip) => chip.integrated);
	return (
		<div className="mt-1 flex min-w-0 flex-wrap items-center gap-1 text-xs" data-workflow-wait={started ? "started" : "waiting"}>
			<span className="mr-0.5 text-muted-foreground">{t(started ? "workflow.wait.startedAfter" : "workflow.wait.heading")}</span>
			{chips.map((chip) => (
				<DependencyChip chip={chip} key={chip.mapId} onOpen={onOpen} started={started} tabbable={tabbable} />
			))}
		</div>
	);
}
