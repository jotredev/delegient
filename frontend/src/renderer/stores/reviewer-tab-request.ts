import { create } from "zustand";

/** How long an ask waits for its session's view; a later visit must not jump to the reviewer. */
export const REVIEWER_TAB_REQUEST_TTL_MS = 15_000;

/** A one-shot ask to show a session's reviewer tab, taken by that session's view once it has the tab. */
export const useReviewerTabRequestStore = create<{ sessionId: string | null; requestedAt: number }>(() => ({ sessionId: null, requestedAt: 0 }));

export function requestReviewerTab(sessionId: string): void {
	useReviewerTabRequestStore.setState({ sessionId, requestedAt: Date.now() });
}

/** True once for the session it was asked for, while fresh; another session leaves it pending, an expired ask is dropped. */
export function takeReviewerTabRequest(sessionId: string): boolean {
	const { sessionId: requested, requestedAt } = useReviewerTabRequestStore.getState();
	if (requested !== sessionId) return false;
	useReviewerTabRequestStore.setState({ sessionId: null, requestedAt: 0 });
	return Date.now() - requestedAt <= REVIEWER_TAB_REQUEST_TTL_MS;
}
