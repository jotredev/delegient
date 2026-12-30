import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { apiClient } from "../../lib/api-client";
import { apiErrorException } from "../../lib/api-error-exception";
import { commitSessionRename } from "../../lib/commit-session-rename";
import { planningChatsQueryRoot, planningQueryRoot } from "../../lib/planning-query";
import { useUiStore } from "../../stores/ui-store";
import type { PlanningChat } from "./usePlanning";

/** Rename, close, resume and delete a planning chat through the session routes. */
export function usePlanningChatActions() {
	const { t } = useTranslation();
	const client = useQueryClient();
	const refresh = () =>
		Promise.all([
			client.invalidateQueries({ queryKey: planningChatsQueryRoot }),
			client.invalidateQueries({ queryKey: planningQueryRoot }),
		]);
	const failed = () => useUiStore.getState().showGlobalToast(t("planning.panel.actionFailed"));
	const path = (sessionId: string) => ({ params: { path: { sessionId } } });

	const close = useMutation({
		mutationFn: async (chat: PlanningChat) => {
			const { error } = await apiClient.POST("/api/v1/sessions/{sessionId}/kill", path(chat.sessionId));
			if (error) throw apiErrorException(error);
		},
		onError: failed,
		onSettled: refresh,
	});
	const resume = useMutation({
		mutationFn: async (chat: PlanningChat) => {
			const { error } = await apiClient.POST("/api/v1/sessions/{sessionId}/restore", path(chat.sessionId));
			if (error) throw apiErrorException(error);
		},
		onError: failed,
		onSettled: refresh,
	});
	const remove = useMutation({
		// Only a closed chat can be deleted; its ideas stay with the project.
		mutationFn: async (chat: PlanningChat) => {
			if (!chat.closed) {
				const { error } = await apiClient.POST("/api/v1/sessions/{sessionId}/kill", path(chat.sessionId));
				if (error) throw apiErrorException(error);
			}
			const { error } = await apiClient.DELETE("/api/v1/sessions/{sessionId}", path(chat.sessionId));
			if (error) throw apiErrorException(error);
		},
		onSettled: refresh,
	});
	const rename = (chat: PlanningChat, title: string) =>
		commitSessionRename(client, { id: chat.sessionId, title: chat.title }, title, { refresh });

	return { close, resume, remove, rename };
}
