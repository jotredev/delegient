import { useQuery } from "@tanstack/react-query";
import type { components } from "../../api/schema";
import { clientForSessionHost } from "../lib/host-clients";
import type { WorkspaceSession } from "../types/workspace";

type WireSnapshot = components["schemas"]["ConversationSnapshotResponse"];
type WireMessage = components["schemas"]["ConversationMessageResponse"];

export type OrchestratorPreviewMessage = {
	id: string;
	role: "user" | "assistant";
	text: string;
};

const MAX_PREVIEW_MESSAGES = 3;
const MAX_PREVIEW_CHARS = 78;

function compactMessageText(raw: string): string {
	const oneLine = raw.replace(/\s+/g, " ").trim();
	if (oneLine.length <= MAX_PREVIEW_CHARS) return oneLine;
	return `${oneLine.slice(0, MAX_PREVIEW_CHARS - 1).trimEnd()}…`;
}

function extractRecentMessages(snapshot: WireSnapshot | undefined): OrchestratorPreviewMessage[] {
	const messages: WireMessage[] = snapshot?.messages ?? [];
	const out: OrchestratorPreviewMessage[] = [];
	for (const msg of messages) {
		if (msg.role !== "user" && msg.role !== "assistant") continue;
		const text = compactMessageText(msg.text ?? "");
		if (!text) continue;
		out.push({ id: msg.id, role: msg.role, text });
	}
	return out.slice(-MAX_PREVIEW_MESSAGES);
}

/**
 * Fetches the last few messages of the active orchestrator conversation so the
 * empty board's "With orchestrator" card can show the live thread instead of
 * placeholder copy. Fails silently to an empty list when unavailable.
 */
export function useOrchestratorPreview(orchestrator: WorkspaceSession | undefined, hostId: string | undefined) {
	const sessionId = orchestrator?.id;
	const enabled = Boolean(sessionId && !orchestrator?.cloud && !orchestrator?.needsResume);

	const query = useQuery({
		queryKey: ["orchestrator-empty-board-preview", hostId ?? "local", sessionId ?? ""],
		enabled,
		retry: false,
		staleTime: 30_000,
		queryFn: async (): Promise<OrchestratorPreviewMessage[]> => {
			if (!sessionId) return [];
			try {
				const result = await clientForSessionHost(hostId).GET("/api/v1/sessions/{sessionId}/conversation", {
					params: { path: { sessionId }, query: { limit: 24, outputLimit: 0 } },
				});
				if (!result || result.error || !result.data) return [];
				return extractRecentMessages(result.data as WireSnapshot);
			} catch {
				return [];
			}
		},
	});

	return {
		messages: query.data ?? [],
		lastActivityAt: orchestrator?.lastInteractionAt ?? orchestrator?.updatedAt,
	};
}
