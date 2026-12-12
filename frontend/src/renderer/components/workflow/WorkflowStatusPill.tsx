import { Check, CircleAlert, GitMerge, GitPullRequest, Hourglass, RefreshCw, Clock } from "@/components/app-icons";
import { cn } from "../../lib/utils";
import { toneClass, type StateGlyph, type StateView } from "../../lib/workflow-presentation";

const iconClass = "size-3.5 shrink-0";

function Glyph({ glyph }: { glyph: StateGlyph }) {
	switch (glyph) {
		case "spinner":
			return <span aria-hidden="true" className="size-3 shrink-0 rounded-full border-2 border-current/30 border-t-current motion-safe:animate-spin" />;
		case "dot":
			return <span aria-hidden="true" className="size-1.5 shrink-0 rounded-full bg-current" />;
		case "merge":
			return <GitMerge aria-hidden="true" className={iconClass} />;
		case "queue":
			return <Clock aria-hidden="true" className={iconClass} />;
		case "check":
			return <Check aria-hidden="true" className={iconClass} />;
		case "alert":
			return <CircleAlert aria-hidden="true" className={iconClass} />;
		case "wait":
			return <Hourglass aria-hidden="true" className={iconClass} />;
		case "pr":
			return <GitPullRequest aria-hidden="true" className={iconClass} />;
		case "sync":
			return <RefreshCw aria-hidden="true" className={iconClass} />;
	}
}

/** The board's tinted status pill: glyph and label, never colour alone. */
export function WorkflowStatusPill({ view, label, glyph }: { view: Pick<StateView, "tone" | "glyph">; label: string; glyph?: StateGlyph }) {
	return (
		<span
			className={cn("wf-pill inline-flex items-center gap-1.5 whitespace-nowrap rounded-full py-0.5 pl-[7px] pr-[9px] text-xs font-medium", toneClass(view.tone))}
			data-workflow-status=""
		>
			<Glyph glyph={glyph ?? view.glyph} />
			{label}
		</span>
	);
}
