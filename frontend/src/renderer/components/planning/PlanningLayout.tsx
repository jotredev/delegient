import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { PageTopbar, PageTopbarTitle } from "../PageTopbar";
import { PlanningChatList } from "./PlanningChatList";

/** Frame of every planning screen: the chats column beside the screen's content. */
export function PlanningLayout({ projectId, children }: { projectId: string; children: ReactNode }) {
	const { t } = useTranslation();
	return (
		<div className="flex h-full min-h-0 flex-col">
			<PageTopbar lead={<PageTopbarTitle as="h1">{t("planning.common.title")}</PageTopbarTitle>} />
			<div className="flex min-h-0 flex-1 gap-2 p-2.5">
				<PlanningChatList key={projectId} projectId={projectId} />
				<div className="flex min-h-0 min-w-0 flex-1 flex-col overflow-y-auto">{children}</div>
			</div>
		</div>
	);
}
