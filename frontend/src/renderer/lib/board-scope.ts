import { isOrchestratorSession, sessionIsActive, type WorkspaceSession } from "../types/workspace";

/** Whether an orchestrator has a Board of its own. A Cloud one has none: its project's board keeps its workers. */
export function hasOwnBoard(session: WorkspaceSession): boolean {
	return isOrchestratorSession(session) && sessionIsActive(session) && !session.cloud;
}

/**
 * Names the orchestrator whose Board holds what a session created or is: a
 * worker's own orchestrator, or the orchestrator itself. Undefined puts it on
 * the project's board: nobody owns it, or its owner ended or was archived.
 */
export function boardOwnerResolver(sessions: readonly WorkspaceSession[]): (sessionId: string | undefined) => string | undefined {
	const byId = new Map(sessions.map((session) => [session.id, session]));
	return (sessionId) => {
		const session = sessionId ? byId.get(sessionId) : undefined;
		if (!session) return undefined;
		const ownerId = isOrchestratorSession(session) ? session.id : session.orchestratorSessionId;
		const owner = ownerId ? byId.get(ownerId) : undefined;
		return owner && hasOwnBoard(owner) ? owner.id : undefined;
	};
}

/**
 * The sessions one board shows: an orchestrator's workers, or for the project
 * the workers no orchestrator holds, and the ended orchestrators themselves.
 */
export function boardScopeSessions(sessions: readonly WorkspaceSession[], orchestratorId?: string): WorkspaceSession[] {
	const ownerOf = boardOwnerResolver(sessions);
	return sessions.filter((session) =>
		isOrchestratorSession(session)
			? orchestratorId === undefined && !sessionIsActive(session)
			: ownerOf(session.id) === orchestratorId,
	);
}
