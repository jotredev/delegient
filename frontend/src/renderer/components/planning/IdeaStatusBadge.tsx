import { useTranslation } from "react-i18next";
import { Check, QuestionMark, LoaderCircle } from "@/components/app-icons";
import type { MessageKey } from "../../i18n/messages";
import { cn } from "../../lib/utils";
import type { PlanningIdea } from "./usePlanning";

type Status = PlanningIdea["status"];

const LABELS: Record<Status, MessageKey> = {
	done: "planning.chat.status.done",
	running: "planning.chat.status.running",
	needs_you: "planning.chat.status.needsYou",
	ready: "planning.chat.status.ready",
	paused: "planning.chat.status.paused",
	idea: "planning.chat.status.idea",
};

// The same mark and tone as the idea cards of the wall.
const TONES: Record<Status, string> = {
	done: "bg-foreground/8 text-muted-foreground",
	running: "bg-status-working/15 text-status-working",
	needs_you: "bg-status-in-review/15 text-status-in-review",
	ready: "bg-status-ready/15 text-status-ready",
	paused: "bg-foreground/8 text-muted-foreground",
	idea: "bg-foreground/8 text-muted-foreground",
};

export function IdeaStatusBadge({ status }: { status: Status }) {
	const { t } = useTranslation();
	const Icon = status === "ready" || status === "done" ? Check : status === "needs_you" ? QuestionMark : status === "running" ? LoaderCircle : undefined;
	return (
		<span className={cn("inline-flex h-6 shrink-0 items-center gap-1.5 rounded-full px-2.5 text-caption font-medium", TONES[status])}>
			{Icon ? <Icon aria-hidden="true" className={cn("size-3", status === "running" && "animate-spin motion-reduce:animate-none")} /> : <span aria-hidden="true" className="size-1.5 rounded-full bg-current" />}
			{t(LABELS[status])}
		</span>
	);
}
