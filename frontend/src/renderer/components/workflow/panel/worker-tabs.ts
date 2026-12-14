import { Activity, AlignLeft, Coins, FilePlus, GitBranch, History, Clock, MessageSquareText, type AppIcon } from "@/components/app-icons";
import type { MessageKey } from "../../../i18n/messages";

export const WORKER_TABS = ["summary", "changes", "instructions", "activity", "history", "git", "time", "usage"] as const;
export type WorkerTab = (typeof WORKER_TABS)[number];

export const workerTabIcon: Record<WorkerTab, AppIcon> = {
	summary: AlignLeft,
	changes: FilePlus,
	instructions: MessageSquareText,
	activity: Activity,
	history: History,
	git: GitBranch,
	time: Clock,
	usage: Coins,
};

export const workerTabLabelKey: Record<WorkerTab, MessageKey> = {
	summary: "workflow.tab.summary",
	changes: "workflow.tab.changes",
	instructions: "workflow.tab.instructions",
	activity: "workflow.tab.activity",
	history: "workflow.tab.history",
	git: "workflow.tab.git",
	time: "workflow.tab.time",
	usage: "workflow.tab.usage",
};

export function isWorkerTab(value: string): value is WorkerTab {
	return (WORKER_TABS as readonly string[]).includes(value);
}
