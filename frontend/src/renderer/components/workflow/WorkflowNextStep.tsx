import { cn } from "../../lib/utils";
import { toneClass, type NodeTone } from "../../lib/workflow-presentation";
import { Tooltip, TooltipContent, TooltipTrigger } from "../ui/tooltip";

/** The card's one line on what is missing or what happens next, on a soft tint of its tone. */
export function WorkflowNextStep({ id, text, tone, tip, onOpen }: { id: string; text: string; tone: NodeTone; tip?: string; onOpen: () => void }) {
	const line = (
		<div
			className={cn(
				"mt-1 break-words rounded-lg px-2 py-1.5 text-[12.5px] leading-snug",
				tone === "idle" ? "bg-(--sb-chip) text-foreground" : "wf-pill",
				tip && "pointer-events-auto relative z-10 cursor-pointer",
				toneClass(tone),
			)}
			data-workflow-next={tone}
			id={id}
			onClick={tip ? onOpen : undefined}
		>
			{text}
		</div>
	);
	if (!tip) return line;
	return (
		<Tooltip>
			<TooltipTrigger asChild>{line}</TooltipTrigger>
			<TooltipContent className="max-w-72">{tip}</TooltipContent>
		</Tooltip>
	);
}
