import { Check, Clock, LoaderCircle, QuestionMark, type AppIcon } from "@/components/app-icons";
import type { MessageKey } from "../../i18n";
import type { PlanningIdea } from "./usePlanning";

export type IdeaStatus = PlanningIdea["status"];

/** A status is always a mark and a word, never colour alone. No mark draws a dot. */
export const IDEA_STATUS: Record<IdeaStatus, { label: MessageKey; tone: string; Icon?: AppIcon; spin?: boolean }> = {
	needs_you: { label: "planning.panel.status.needsYou", tone: "bg-status-in-review/15 text-status-in-review", Icon: QuestionMark },
	ready: { label: "planning.panel.status.ready", tone: "bg-status-ready/15 text-status-ready", Icon: Check },
	queued: { label: "planning.panel.status.queued", tone: "bg-status-working/15 text-status-working", Icon: Clock },
	running: { label: "planning.panel.status.running", tone: "bg-status-working/15 text-status-working", Icon: LoaderCircle, spin: true },
	paused: { label: "planning.panel.status.paused", tone: "bg-foreground/8 text-muted-foreground" },
	idea: { label: "planning.panel.status.idea", tone: "bg-foreground/8 text-muted-foreground" },
	done: { label: "planning.panel.status.done", tone: "bg-foreground/8 text-muted-foreground", Icon: Check },
};

export type IdeaFilter = "all" | "undecided" | "ready" | "running";

/** Finished ideas are never in a filter; the wall lists them behind their own button. */
export function matchesFilter(idea: PlanningIdea, filter: IdeaFilter): boolean {
	if (idea.status === "done") return false;
	switch (filter) {
		case "all":
			return true;
		case "undecided":
			return idea.status === "needs_you" || idea.status === "paused";
		case "running":
			return idea.status === "running" || idea.status === "queued";
		default:
			return idea.status === filter;
	}
}
