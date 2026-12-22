import { Check, CircleAlert, GitMerge, GitPullRequest } from "@/components/app-icons";
import { useState } from "react";
import { useTruncatedText } from "../../hooks/useTruncatedText";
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

/** The board's tinted status pill: glyph and label, never colour alone. */
export function WorkflowStatusPill({ view, label, glyph }: { view: Pick<StateView, "tone" | "glyph">; label: string; glyph?: StateGlyph }) {
	const { ref, isTruncated } = useTruncatedText<HTMLSpanElement>(label);
	const [open, setOpen] = useState(false);
	return (
		// The tooltip only ever opens for a cut label; a label that fits would repeat itself.
		<Tooltip onOpenChange={setOpen} open={isTruncated && open}>
			<TooltipTrigger asChild>
				<span
					className={cn(
						"wf-pill inline-flex min-w-0 max-w-full items-center gap-1.5 whitespace-nowrap rounded-full py-0.5 pl-[7px] pr-[9px] text-xs font-medium",
						// Cards ignore the pointer outside their controls; a cut pill has to take it to be hovered.
						isTruncated && "pointer-events-auto relative z-10",
						toneClass(view.tone),
					)}
					data-workflow-status=""
				>
					<Glyph glyph={glyph ?? view.glyph} />
					<span className="min-w-0 truncate" data-workflow-status-label="" ref={ref}>
						{label}
					</span>
				</span>
			</TooltipTrigger>
			<TooltipContent>{label}</TooltipContent>
		</Tooltip>
	);
}
