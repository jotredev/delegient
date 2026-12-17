import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { WorkspaceSession } from "../types/workspace";
import { SessionPreviewCardAdapter } from "./SessionsBoardAdapters";
import { TooltipProvider } from "./ui/tooltip";

const terminateState = vi.hoisted(() => vi.fn((..._args: unknown[]) => ({ error: null, isPending: false })));
const scmSummary = vi.hoisted(() => vi.fn((..._args: unknown[]) => ({ data: undefined })));
vi.mock("../hooks/useTerminateSession", async (importOriginal) => ({
	...(await importOriginal<typeof import("../hooks/useTerminateSession")>()),
	useTerminateSessionState: terminateState,
}));
vi.mock("../hooks/useSessionScmSummary", () => ({ useSessionScmSummary: scmSummary }));

const session: WorkspaceSession = {
	id: "s1", workspaceId: "p1", workspaceName: "acme/web", title: "Login flow", provider: "codex", status: "working",
	kanbanColumn: "building", updatedAt: "2026-10-24T00:00:00Z", prs: [],
};

describe("SessionPreviewCardAdapter", () => {
	afterEach(() => cleanup());

	it("does not watch the board query cache, but still loads the PR details it shows", () => {
		render(
			<QueryClientProvider client={new QueryClient()}>
				<TooltipProvider>
					<SessionPreviewCardAdapter session={session} />
				</TooltipProvider>
			</QueryClientProvider>,
		);
		// The static card has no Archive button, so it has no use for the board data.
		expect(terminateState).toHaveBeenCalledWith("s1", undefined, false);
		expect(scmSummary.mock.calls[0]?.[1]).toBe(true);
	});
});
