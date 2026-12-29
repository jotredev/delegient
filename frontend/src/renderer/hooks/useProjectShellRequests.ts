import { useQueryClient } from "@tanstack/react-query";
import { useNavigate, useParams } from "@tanstack/react-router";
import { useEffect, useRef } from "react";
import { useTranslation } from "react-i18next";
import { apiErrorMessage } from "../lib/api-client";
import { canOpenProjectShell, type WorkspaceSummary } from "../types/workspace";
import { useUiStore } from "../stores/ui-store";
import { isProjectShell, projectTerminalScope, useResetProjectTerminalOnLeave } from "./useProjectTerminals";
import { nextShellTerminalTitle, shellTerminalsQueryOptionsForHost, useOpenShellTerminal } from "./useShellTerminals";

/**
 * The single consumer of `requestProjectShell`: shows the project's board and
 * opens a new terminal tab beside it, in the project's own folder.
 */
export function useProjectShellRequests(workspaces: readonly WorkspaceSummary[]) {
	const { t } = useTranslation();
	const navigate = useNavigate();
	const queryClient = useQueryClient();
	const params = useParams({ strict: false }) as { hostId?: string; projectId?: string; sessionId?: string };
	const request = useUiStore((state) => state.projectShellRequest);
	// Seeded to the current value so a mount never opens a terminal unasked.
	const handledRef = useRef(request?.nonce);
	const { open, error } = useOpenShellTerminal(request?.hostId);

	useResetProjectTerminalOnLeave(
		params.projectId && !params.sessionId ? projectTerminalScope(params.projectId, params.hostId) : "",
	);

	useEffect(() => {
		if (!request || handledRef.current === request.nonce) return;
		handledRef.current = request.nonce;
		const { projectId, hostId } = request;
		const workspace = hostId ? undefined : workspaces.find((candidate) => candidate.id === projectId);
		if (workspace && !canOpenProjectShell(workspace)) return;
		void (async () => {
			// The tab is numbered among this project's own, so the list comes first.
			const shells = await queryClient.ensureQueryData(shellTerminalsQueryOptionsForHost(hostId)).catch(() => []);
			const shell = open({ projectId, title: nextShellTerminalTitle(shells.filter(isProjectShell(projectId))) });
			useUiStore.getState().selectProjectTerminal({ scope: projectTerminalScope(projectId, hostId), handleId: shell.handleId });
			void navigate(hostId
				? { to: "/host/$hostId/project/$projectId", params: { hostId, projectId } }
				: { to: "/projects/$projectId", params: { projectId } });
		})();
	}, [navigate, open, queryClient, request, workspaces]);

	useEffect(() => {
		if (error) useUiStore.getState().showGlobalToast(t("terminal.projectOpenFailed"), apiErrorMessage(error), "error");
	}, [error, t]);
}
