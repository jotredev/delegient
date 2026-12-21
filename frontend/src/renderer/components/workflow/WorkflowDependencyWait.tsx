import { useTranslation } from "react-i18next";
import { Check } from "@/components/app-icons";
import { cn } from "../../lib/utils";
import type { WaitingChip } from "../../lib/workflow-graph";
import { toneClass, workerPillView } from "../../lib/workflow-presentation";
import { Tooltip, TooltipContent, TooltipTrigger } from "../ui/tooltip";

function DependencyChip({ chip, onOpen, tabbable }: { chip: WaitingChip; onOpen: (mapId: string) => void; tabbable: boolean }) {
	const { t } = useTranslation();
	const view = workerPillView({ state: chip.state, displayStatus: chip.displayStatus });
	const tone = chip.integrated ? "merged" : view.tone;
	const word = chip.integrated ? t("workflow.wait.chipIntegrated") : t(view.labelKey).toLowerCase();
	const tip = t(chip.integrated ? "workflow.wait.chipTipDone" : "workflow.wait.chipTipPending", { number: chip.number });
	return (
		<Tooltip>
			<TooltipTrigger asChild>
				<button
					aria-label={`${tip}`}
					className={cn(
						"pointer-events-auto relative z-10 inline-flex cursor-pointer items-center gap-1 whitespace-nowrap rounded-full py-0.5 pl-1.5 pr-2 text-[11.5px] text-(--wf-tone) focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring",
						"bg-[color-mix(in_srgb,var(--wf-tone)_13%,transparent)]",
						toneClass(tone),
					)}
					data-workflow-chip={chip.mapId}
					tabIndex={tabbable ? 0 : -1}
					onClick={(event) => {
						event.stopPropagation();
						onOpen(chip.mapId);
					}}
					type="button"
				>
					{chip.integrated ? <Check aria-hidden="true" className="size-[11px]" /> : <span aria-hidden="true" className="size-1.5 rounded-full bg-current" />}
					<b className="font-medium">#{chip.number}</b> {word}
				</button>
			</TooltipTrigger>
			<TooltipContent>{tip}</TooltipContent>
		</Tooltip>
	);
}

/**
 * What a worker waits on, inside its own card: «Espera a · N de M listos» with a segmented bar
 * and one chip per dependency, or «Empezó tras» once every dependency is integrated.
 */
export function WorkflowDependencyWait({ chips, onOpen, tabbable = true }: { chips: WaitingChip[]; onOpen: (mapId: string) => void; tabbable?: boolean }) {
	const { t } = useTranslation();
	if (chips.length === 0) return null;
	const done = chips.filter((chip) => chip.integrated).length;
	const chipRow = chips.map((chip) => <DependencyChip chip={chip} key={chip.mapId} onOpen={onOpen} tabbable={tabbable} />);
	if (done === chips.length) {
		return (
			<div className="mt-1 flex flex-wrap items-center gap-1.5 text-xs" data-workflow-wait="started">
				<span className="text-muted-foreground">{t("workflow.wait.startedAfter")}</span>
				{chipRow}
			</div>
		);
	}
	return (
		<div className="mt-1 flex flex-col gap-[7px] rounded-[10px] bg-(--sb-lane) px-[9px] py-2" data-workflow-wait="waiting">
			<div className="flex items-center gap-2 text-xs text-muted-foreground">
				<span className="font-medium text-foreground">{t("workflow.wait.heading")}</span>
				<span className="ml-auto tabular-nums">{t("workflow.wait.count", { done, total: chips.length })}</span>
			</div>
			<div aria-hidden="true" className="flex h-1 gap-[3px]" data-workflow-wait-bar="">
				{chips.map((chip) => (
					<i className={cn("flex-1 rounded-full", chip.integrated ? "bg-(--sb-purple)" : "bg-(--sb-chip)")} key={chip.mapId} />
				))}
			</div>
			<div className="flex flex-wrap gap-1">{chipRow}</div>
		</div>
	);
}
