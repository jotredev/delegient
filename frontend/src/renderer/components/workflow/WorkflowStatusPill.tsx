import { Check, CircleAlert, GitMerge, GitPullRequest } from "@/components/app-icons";
import { cn } from "../../lib/utils";
import { toneClass, type StateGlyph, type StateView } from "../../lib/workflow-presentation";
import { Tooltip, TooltipContent, TooltipTrigger } from "../ui/tooltip";

const iconClass = "size-3.5 shrink-0";

function Glyph({ glyph }: { glyph: StateGlyph }) {
	switch (glyph) {
		case "spinner":
			return <span aria-hidden="true" className="size-3 shrink-0 rounded-full border-2 border-current/30 border-t-current motion-safe:animate-spin" />;
		case "dot":
			return <span aria-hidden="true" className="size-1.5 shrink-0 rounded-full bg-current" />;
		case "merge":
			return <GitMerge aria-hidden="true" className={iconClass} />;
		case "check":
			return <Check aria-hidden="true" className={iconClass} />;
		case "alert":
			return <CircleAlert aria-hidden="true" className={iconClass} />;
		case "question":
			return (
				<span aria-hidden="true" className="w-3 shrink-0 text-center text-[13px] font-bold leading-none">
					?
				</span>
			);
		case "pr":
			return <GitPullRequest aria-hidden="true" className={iconClass} />;
	}
}

/**
 * The board's tinted status pill: glyph and label, never colour alone. It keeps its width and pushes
 * the time to the next line; only a label wider than the card wraps, and none is cut. `tip` adds a
 * fact the label leaves out.
 */
export function WorkflowStatusPill({ view, label, glyph, tip }: { view: Pick<StateView, "tone" | "glyph">; label: string; glyph?: StateGlyph; tip?: string }) {
	const pill = (
		<span
			className={cn(
				"wf-pill inline-flex min-w-0 max-w-full shrink-0 items-center gap-1.5 rounded-xl py-0.5 pl-[7px] pr-[9px] text-xs font-medium",
				// Cards ignore the pointer outside their controls; a pill with a tooltip has to take it.
				tip && "pointer-events-auto relative z-10",
				toneClass(view.tone),
			)}
			data-workflow-status=""
		>
			<Glyph glyph={glyph ?? view.glyph} />
			<span className="min-w-0 break-words" data-workflow-status-label="">
				{label}
			</span>
		</span>
	);
	if (!tip) return pill;
	return (
		<Tooltip>
			<TooltipTrigger asChild>{pill}</TooltipTrigger>
			<TooltipContent>{tip}</TooltipContent>
		</Tooltip>
	);
}
