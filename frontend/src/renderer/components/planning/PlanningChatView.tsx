import { useTranslation } from "react-i18next";
import { apiErrorMessage } from "../../lib/api-client";
import { useResolvedTheme } from "../../stores/ui-store";
import { SessionChatSurface } from "../chat/SessionChatSurface";
import { PlanningChatIdeas } from "./PlanningChatIdeas";
import { usePlanningSession } from "./usePlanningSession";

export function PlanningChatView({ projectId, sessionId }: { projectId: string; sessionId: string }) {
	const { t } = useTranslation();
	const session = usePlanningSession(projectId, sessionId);
	const theme = useResolvedTheme();
	if (session.isPending) return null;
	if (!session.data) {
		return (
			<p role="alert" className="p-6 text-sm text-muted-foreground">
				{session.error ? apiErrorMessage(session.error) : t("planning.chat.chatUnavailable")}
			</p>
		);
	}
	return (
		<div className="flex h-full min-h-0">
			<div className="min-h-0 min-w-0 flex-1">
				<SessionChatSurface key={sessionId} session={session.data} theme={theme} daemonReady planning />
			</div>
			<PlanningChatIdeas key={sessionId} projectId={projectId} sessionId={sessionId} />
		</div>
	);
}
