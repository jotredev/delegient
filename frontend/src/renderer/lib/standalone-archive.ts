import {
	ownScratchpadWorkspaces,
	isOrchestratorSession,
	workerSessions,
	type WorkspaceSession,
	type WorkspaceSummary,
} from "../types/workspace";

/**
 * Whether a session belongs in Archive (the board's, Scratchpad's, Cmd+K's
 * count). Live merged sessions stay on the lanes; a terminated runtime is
 * archived even when its SCM outcome is still `merged`, which is exactly what
 * the daemon's `archive` column means.
 */
export function isArchivedSession(session: WorkspaceSession): boolean {
	return (
		session.kanbanColumn === "archive" ||
		session.isTerminated === true ||
		session.status === "terminated"
	);
}

/**
 * What a project's Archived sessions lists: its archived workers and its
 * archived orchestrators, which only leave the sidebar once terminated.
 */
export function archivedProjectSessions(sessions: readonly WorkspaceSession[]): WorkspaceSession[] {
	return sessions.filter((session) => (isOrchestratorSession(session) ? session.isTerminated === true : isArchivedSession(session)));
}

export function archivedStandaloneSessions(
	workspaces: readonly WorkspaceSummary[],
): WorkspaceSession[] {
	return workerSessions(ownScratchpadWorkspaces(workspaces).flatMap((workspace) => workspace.sessions))
		.filter(isArchivedSession)
		.sort((left, right) => right.updatedAt.localeCompare(left.updatedAt));
}
