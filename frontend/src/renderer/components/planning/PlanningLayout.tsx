import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { PageTopbar } from "../PageTopbar";
import { useIssueCheck } from "./IdeaLaunch";
import { PlanningChatList } from "./PlanningChatList";
import { PlanningTabs } from "./PlanningTabs";

/** Frame of every planning screen: the chats column beside the screen's content. */
export function PlanningLayout({ projectId, children }: { projectId: string; children: ReactNode }) {
	const { t } = useTranslation();
	useIssueCheck(projectId);
	return (
		<div className="flex h-full min-h-0 flex-col">
			<h1 className="sr-only">{t("planning.common.title")}</h1>
			<PageTopbar lead={<PlanningTabs projectId={projectId} />} />
			<div className="@container flex min-h-0 flex-1 gap-2 p-2.5">
				<PlanningChatList key={projectId} projectId={projectId} />
				<div className="flex min-h-0 min-w-0 flex-1 flex-col overflow-y-auto">{children}</div>
			</div>
		</div>
	);
}
