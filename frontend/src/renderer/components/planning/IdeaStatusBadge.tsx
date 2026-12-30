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

const TONES: Record<Status, string> = {
	done: "bg-muted text-muted-foreground",
	running: "bg-accent-weak text-accent",
	needs_you: "bg-warning/15 text-warning",
	ready: "bg-success/15 text-success",
	paused: "bg-muted text-muted-foreground",
	idea: "bg-muted text-muted-foreground",
};

export function IdeaStatusBadge({ status }: { status: Status }) {
	const { t } = useTranslation();
	const Icon = status === "ready" || status === "done" ? Check : status === "needs_you" ? QuestionMark : status === "running" ? LoaderCircle : undefined;
	return (
		<span className={cn("inline-flex h-6 shrink-0 items-center gap-1.5 rounded-full px-2.5 text-caption font-medium", TONES[status])}>
			{Icon ? <Icon aria-hidden="true" className="size-3" /> : <span aria-hidden="true" className="size-1.5 rounded-full bg-current" />}
			{t(LABELS[status])}
		</span>
	);
}
