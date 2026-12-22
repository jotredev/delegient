import { create } from "zustand";

/** A one-shot ask to show a session's reviewer tab, taken by that session's view once it has the tab. */
export const useReviewerTabRequestStore = create<{ sessionId: string | null }>(() => ({ sessionId: null }));

export function requestReviewerTab(sessionId: string): void {
	useReviewerTabRequestStore.setState({ sessionId });
}

/** True once for the session it was asked for; another session leaves it pending. */
export function takeReviewerTabRequest(sessionId: string): boolean {
	if (useReviewerTabRequestStore.getState().sessionId !== sessionId) return false;
	useReviewerTabRequestStore.setState({ sessionId: null });
	return true;
}
