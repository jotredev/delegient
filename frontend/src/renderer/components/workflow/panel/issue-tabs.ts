import { AlignLeft, Clock, MessageSquareText, Users, type AppIcon } from "@/components/app-icons";
import type { MessageKey } from "../../../i18n/messages";

export const ISSUE_TABS = ["summary", "instructions", "workers", "time"] as const;
export type IssueTab = (typeof ISSUE_TABS)[number];

export const issueTabIcon: Record<IssueTab, AppIcon> = {
	summary: AlignLeft,
	instructions: MessageSquareText,
	workers: Users,
	time: Clock,
};

export const issueTabLabelKey: Record<IssueTab, MessageKey> = {
	summary: "workflow.tab.summary",
	instructions: "workflow.tab.instructions",
	workers: "workflow.tab.workers",
	time: "workflow.tab.time",
};

export function isIssueTab(value: string): value is IssueTab {
	return (ISSUE_TABS as readonly string[]).includes(value);
}
