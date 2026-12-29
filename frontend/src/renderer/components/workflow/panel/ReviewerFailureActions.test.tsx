import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

const { postMock, navigateMock, requestMock, agentsState } = vi.hoisted(() => ({
	postMock: vi.fn(),
	navigateMock: vi.fn(),
	requestMock: vi.fn(),
	agentsState: { data: { agents: [] as unknown[] } },
}));

vi.mock("../../../lib/host-clients", () => ({ clientForSessionHost: () => ({ POST: postMock }) }));
vi.mock("../../../lib/navigate-to-session", () => ({ useNavigateToSession: () => navigateMock }));
vi.mock("../../../stores/reviewer-tab-request", () => ({ requestReviewerTab: requestMock }));
vi.mock("../../../hooks/useAgentReadinessQuery", () => ({
	useAgentReadinessQuery: () => agentsState,
	useEnsureAgentReadiness: () => undefined,
}));

import { ReviewerFailureActions } from "./ReviewerFailureActions";

const agent = (id: string, label: string, state = "installed") => ({
	id,
	label,
	installation: { state, freshness: "fresh" },
	authentication: { state: "authorized", freshness: "fresh" },
	effectiveReadiness: "ready",
	usageCount: 0,
});

let client: QueryClient;
function show(prUrl?: string) {
	client = new QueryClient();
	const invalidate = vi.spyOn(client, "invalidateQueries");
	render(
		<QueryClientProvider client={client}>
			<ReviewerFailureActions currentHarness="codex" projectId="proj" prUrl={prUrl} workerSessionId="worker-1" />
		</QueryClientProvider>,
	);
	return invalidate;
}

const retry = () => screen.getByRole("button", { name: "Retry review" });
const change = () => screen.getByRole("button", { name: "Change reviewer" });
const path = { params: { path: { sessionId: "worker-1" } } };

describe("ReviewerFailureActions", () => {
	beforeEach(() => {
		postMock.mockReset().mockResolvedValue({ data: {}, error: undefined });
		navigateMock.mockReset();
		requestMock.mockReset();
		agentsState.data = { agents: [agent("codex", "Codex"), agent("claude-code", "Claude Code"), agent("aider", "Aider", "not_installed")] };
	});

	it("retries the reviewer that failed with a rerun on the worker's trigger endpoint and refreshes the plan", async () => {
		const invalidate = show();
		await userEvent.click(retry());
		expect(postMock).toHaveBeenCalledTimes(1);
		expect(postMock).toHaveBeenCalledWith("/api/v1/sessions/{sessionId}/reviews/trigger", { ...path, body: { harness: "codex", rerun: true } });
		await waitFor(() => expect(invalidate).toHaveBeenCalledWith({ queryKey: ["workflow-plan"] }));
		expect(invalidate).toHaveBeenCalledWith({ queryKey: ["session-reviews", "worker-1"] });
	});

	it("limits both the retry and the reviewer change to the PR it was given", async () => {
		const prUrl = "https://github.com/o/r/pull/9";
		show(prUrl);
		await userEvent.click(retry());
		expect(postMock).toHaveBeenLastCalledWith("/api/v1/sessions/{sessionId}/reviews/trigger", { ...path, body: { harness: "codex", prUrl, rerun: true } });
		await waitFor(() => expect(change()).toBeEnabled());
		await userEvent.click(change());
		await userEvent.click(screen.getByRole("menuitem", { name: "Claude Code" }));
		await waitFor(() => expect(postMock).toHaveBeenCalledTimes(3));
		expect(postMock).toHaveBeenLastCalledWith("/api/v1/sessions/{sessionId}/reviews/trigger", { ...path, body: { prUrl, rerun: true } });
	});

	it("offers the ready reviewers except the current one, then switches and relaunches", async () => {
		show();
		await userEvent.click(change());
		expect(screen.getAllByRole("menuitem").map((item) => item.textContent)).toEqual(["Claude Code"]);
		await userEvent.click(screen.getByRole("menuitem", { name: "Claude Code" }));
		await waitFor(() => expect(postMock).toHaveBeenCalledTimes(2));
		expect(postMock.mock.calls).toEqual([
			["/api/v1/sessions/{sessionId}/reviews/switch", { ...path, body: { harness: "claude-code" } }],
			["/api/v1/sessions/{sessionId}/reviews/trigger", { ...path, body: { rerun: true } }],
		]);
	});

	it("disables both mutating buttons while a request is pending", async () => {
		postMock.mockReturnValue(new Promise(() => {}));
		show();
		await userEvent.click(retry());
		await waitFor(() => expect(retry()).toBeDisabled());
		expect(change()).toBeDisabled();
		await userEvent.click(retry());
		expect(postMock).toHaveBeenCalledTimes(1);
	});

	it("says why it could not do it", async () => {
		postMock.mockResolvedValue({ error: { message: "reviewer is busy" } });
		show();
		await userEvent.click(retry());
		expect(await screen.findByRole("alert")).toHaveTextContent("Could not do it: reviewer is busy");
		expect(retry()).toBeEnabled();
	});

	it("does not relaunch when the switch fails", async () => {
		postMock.mockResolvedValue({ error: { message: "no such reviewer" } });
		show();
		await userEvent.click(change());
		await userEvent.click(screen.getByRole("menuitem", { name: "Claude Code" }));
		expect(await screen.findByRole("alert")).toHaveTextContent("no such reviewer");
		expect(postMock).toHaveBeenCalledTimes(1);
	});

	it("opens the worker on its reviewer tab", async () => {
		show();
		await userEvent.click(screen.getByRole("button", { name: "Open conversation" }));
		expect(requestMock).toHaveBeenCalledWith("worker-1");
		expect(navigateMock).toHaveBeenCalledWith("proj", "worker-1", undefined);
		expect(postMock).not.toHaveBeenCalled();
	});
});
