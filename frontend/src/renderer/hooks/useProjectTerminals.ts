import { useEffect } from "react";
import { LOCAL_HOST, refKey, type HostId } from "../lib/hosts";
import { useUiStore } from "../stores/ui-store";
import { adoptedShellHandle, useCloseShellTerminal, useRenameShellTerminal, useShellTerminals, type ShellTerminal } from "./useShellTerminals";

export const projectTerminalScope = (projectId: string, hostId?: HostId) => refKey({ host: hostId ?? LOCAL_HOST, id: projectId });

/** A project's own shells: opened in its folder, outside any session. */
export const isProjectShell = (projectId: string) => (shell: ShellTerminal) =>
	shell.projectId === projectId && !shell.sessionId && !shell.cloud;

/** The terminal tabs beside a project's board, and which one is shown. */
export function useProjectTerminals(projectId: string | undefined, hostId?: HostId) {
	const query = useShellTerminals(hostId);
	const shells = projectId ? (query.data ?? []).filter(isProjectShell(projectId)) : [];
	const selection = useUiStore((state) => state.projectTerminal);
	const select = useUiStore((state) => state.selectProjectTerminal);
	const scope = projectId ? projectTerminalScope(projectId, hostId) : "";
	const selected = selection && selection.scope === scope ? selection.handleId : undefined;
	// A tab selected while still being created follows the shell it became.
	const selectedHandle = selected ? (adoptedShellHandle(selected) ?? selected) : undefined;
	const active = shells.find((shell) => shell.handleId === selectedHandle);
	const { mutate: closeShell } = useCloseShellTerminal(hostId);
	const { mutate: renameShell } = useRenameShellTerminal(hostId);
	const show = (handleId: string | undefined) => select(handleId ? { scope, handleId } : null);

	return {
		shells,
		active,
		show,
		add: () => projectId && useUiStore.getState().requestProjectShell(projectId, hostId),
		rename: (handleId: string, title: string) => renameShell({ handleId, title }),
		close: (handleId: string) => {
			if (handleId === active?.handleId) {
				const index = shells.indexOf(active);
				show((shells[index - 1] ?? shells[index + 1])?.handleId);
			}
			closeShell(handleId);
		},
	};
}

export type ProjectTerminals = ReturnType<typeof useProjectTerminals>;

/** Leaving a board returns it to the board the next time it is opened. */
export function useResetProjectTerminalOnLeave(boardScope: string) {
	useEffect(() => {
		const { projectTerminal, selectProjectTerminal } = useUiStore.getState();
		if (projectTerminal && projectTerminal.scope !== boardScope) selectProjectTerminal(null);
	}, [boardScope]);
}
