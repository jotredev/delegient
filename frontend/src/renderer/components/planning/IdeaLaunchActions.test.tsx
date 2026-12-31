import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { IdeaLaunchActions } from "./IdeaLaunchActions";
import type { PlanningIdea } from "./usePlanning";

const { postMock, getMock, navigateMock } = vi.hoisted(() => ({
	postMock: vi.fn(),
	getMock: vi.fn(),
	navigateMock: vi.fn(),
}));

vi.mock("@tanstack/react-router", () => ({ useNavigate: () => navigateMock }));
vi.mock("../../lib/api-client", async (importOriginal) => ({
	...(await importOriginal<typeof import("../../lib/api-client")>()),
	apiClient: { GET: getMock, POST: postMock },
}));

function idea(overrides: Partial<PlanningIdea> = {}): PlanningIdea {
	return {
		id: "a",
		projectId: "p",
		chatSessionId: null,
		chatTitle: "",
		title: "Alpha",
		summary: "",
		status: "ready",
		complete: true,
		author: "agent",
		version: 1,
		questions: [],
		pendingQuestions: 0,
		doneAt: null,
		issue: null,
		launches: [],
		progress: null,
		createdAt: "2026-12-30T00:00:00Z",
		updatedAt: "2026-12-30T00:00:00Z",
		...overrides,
	};
}

const issue = (number: number) => ({ provider: "github", repo: "o/r", number, url: `https://github.com/o/r/issues/${number}`, closedAt: null });
const running = (id: string, session: string) =>
	idea({ id, status: "running", launches: [{ id: `l-${id}`, orchestratorSessionId: session, integratedAt: null, createdAt: "2026-12-30T00:00:00Z" }] });

const failure = (code: string, message: string) => ({ error: { code, message }, response: { status: 409 } });

function show(ideas: PlanningIdea[], layout: "card" | "panel" = "card") {
	const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
	return render(
		<QueryClientProvider client={client}>
			<IdeaLaunchActions ideas={ideas} layout={layout} />
		</QueryClientProvider>,
	);
}

const toOrchestrator = { to: "/projects/$projectId/sessions/$sessionId", params: { projectId: "p", sessionId: "p-9" } };
const sent = (call: number) => postMock.mock.calls[call][1].body;

beforeEach(() => {
	postMock.mockReset();
	navigateMock.mockReset();
	getMock.mockReset().mockResolvedValue({ data: { ideas: [] } });
});

describe("IdeaLaunchActions", () => {
	it("names the launch in full outside the cards", () => {
		show([idea()], "panel");
		expect(screen.getByRole("button", { name: "Open orchestrator" })).toBeEnabled();
	});

	it("launches the ideas and opens the orchestrator", async () => {
		postMock.mockResolvedValue({ data: { sessionId: "p-9" } });
		show([idea(), idea({ id: "b", title: "Beta" })]);

		await userEvent.click(screen.getByRole("button", { name: "Launch" }));

		await waitFor(() => expect(navigateMock).toHaveBeenCalledWith(toOrchestrator));
		expect(postMock.mock.calls[0][0]).toBe("/api/v1/projects/{projectId}/planning/launch");
		expect(sent(0)).toMatchObject({ ideaIds: ["a", "b"], requestId: expect.any(String) });
	});

	it("repeats the same request after a lost answer", async () => {
		postMock.mockRejectedValueOnce(new TypeError("Failed to fetch")).mockResolvedValue({ data: { sessionId: "p-9" } });
		show([idea()]);

		await userEvent.click(screen.getByRole("button", { name: "Launch" }));
		expect(await screen.findByRole("alert")).toHaveTextContent("It will not open twice");
		await userEvent.click(screen.getByRole("button", { name: "Launch" }));

		await waitFor(() => expect(navigateMock).toHaveBeenCalled());
		expect(sent(1).requestId).toBe(sent(0).requestId);
	});

	it("shows a refused launch and lets the person try again", async () => {
		postMock.mockResolvedValueOnce(failure("PLANNING_PROMPT_TOO_LONG", "raw")).mockResolvedValue({ data: { sessionId: "p-9" } });
		show([idea()]);

		await userEvent.click(screen.getByRole("button", { name: "Launch" }));
		expect(await screen.findByRole("alert")).toHaveTextContent("do not fit in one orchestrator");
		await userEvent.click(screen.getByRole("button", { name: "Launch" }));

		await waitFor(() => expect(navigateMock).toHaveBeenCalled());
		expect(sent(1).requestId).not.toBe(sent(0).requestId);
	});

	it("says what is still to decide before launching", async () => {
		postMock.mockResolvedValue({ data: { sessionId: "p-9" } });
		show([
			idea({
				pendingQuestions: 1,
				questions: [{ id: "q", text: "Which color?", options: [], answer: "", askedAt: "2026-12-30T00:00:00Z", answeredAt: null }],
			}),
		]);

		await userEvent.click(screen.getByRole("button", { name: "Launch" }));
		expect(screen.getByRole("dialog")).toHaveTextContent("Which color?");
		expect(postMock).not.toHaveBeenCalled();
		await userEvent.click(screen.getByRole("button", { name: "Open anyway" }));

		await waitFor(() => expect(navigateMock).toHaveBeenCalledWith(toOrchestrator));
	});

	it("opens the running orchestrator instead of launching again", async () => {
		show([running("a", "p-9")]);

		expect(screen.queryByRole("button", { name: "Launch" })).toBeNull();
		expect(screen.queryByRole("button", { name: "Create issue" })).toBeNull();
		await userEvent.click(screen.getByRole("button", { name: "View orchestrator" }));

		expect(navigateMock).toHaveBeenCalledWith(toOrchestrator);
		expect(postMock).not.toHaveBeenCalled();
	});

	it("does not mix a running idea with others, or different issues", () => {
		const { unmount } = show([running("a", "p-9"), idea({ id: "b", title: "Beta" })]);
		expect(screen.getByRole("button", { name: "Launch" })).toBeDisabled();
		expect(screen.getByText(/Already being worked on/)).toBeInTheDocument();
		unmount();

		show([idea({ issue: issue(1) }), idea({ id: "b", issue: issue(2) })]);
		expect(screen.getByRole("button", { name: "Launch" })).toBeDisabled();
		expect(screen.getByText(/different issues/)).toBeInTheDocument();
		expect(screen.queryByRole("button", { name: "Create issues" })).toBeNull();
	});

	it("takes the same number on another server for a different issue", () => {
		const on = (host: string) => ({ ...issue(7), provider: "gitlab", repo: "org/app", url: `https://${host}/org/app/-/issues/7` });

		const { unmount } = show([idea({ issue: on("gitlab.com") }), idea({ id: "b", issue: on("GitLab.com:443") })]);
		expect(screen.getByRole("button", { name: "Launch" })).toBeEnabled();
		unmount();

		show([idea({ issue: on("gitlab.com") }), idea({ id: "b", issue: on("git.example.com") })]);
		expect(screen.getByRole("button", { name: "Launch" })).toBeDisabled();
		expect(screen.getByText(/different issues/)).toBeInTheDocument();
	});

	it("confirms repository and titles, then says which issue failed and retries", async () => {
		const results = (second: object) => ({
			data: { provider: "github", repo: "o/r", results: [{ ideaId: "a", title: "Alpha", issue: issue(7) }, { ideaId: "b", title: "Beta", fingerprint: "b1", ...second }] },
		});
		postMock
			.mockResolvedValueOnce({ data: { provider: "github", repo: "o/r", results: [{ ideaId: "a", title: "Alpha", fingerprint: "a1" }, { ideaId: "b", title: "Beta", fingerprint: "b1" }] } })
			.mockResolvedValueOnce(results({ error: "403 forbidden", errorCode: "PLANNING_ISSUE_REJECTED" }))
			.mockResolvedValueOnce(results({ issue: issue(8) }));
		show([idea(), idea({ id: "b", title: "Beta" })]);

		await userEvent.click(screen.getByRole("button", { name: "Create issues" }));
		const dialog = await screen.findByRole("dialog");
		expect(dialog).toHaveTextContent("o/r");
		expect(dialog).toHaveTextContent("Alpha");
		expect(dialog).toHaveTextContent("Beta");
		expect(sent(0)).toEqual({ ideaIds: ["a", "b"], preview: true });

		await userEvent.click(screen.getByRole("button", { name: "Create" }));
		await waitFor(() => expect(dialog).toHaveTextContent("Not created: 403 forbidden"));
		expect(dialog).toHaveTextContent("Created #7");

		await userEvent.click(screen.getByRole("button", { name: "Retry" }));
		await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
		expect(sent(1)).toEqual({ ideaIds: ["a", "b"], preview: false, fingerprints: { a: "a1", b: "b1" } });
		expect(sent(2)).toEqual({ ideaIds: ["a", "b"], preview: false, fingerprints: { b: "b1" } });
	});

	it("shows the new preview and asks again when what would be published changed", async () => {
		const answer = (title: string, fingerprint: string, extra: object = {}) => ({
			data: { provider: "github", repo: "o/r", results: [{ ideaId: "a", title, fingerprint }], ...extra },
		});
		postMock
			.mockResolvedValueOnce(answer("Alpha", "old"))
			.mockResolvedValueOnce(answer("Alpha, rewritten", "new", { changed: true }))
			.mockResolvedValueOnce({ data: { provider: "github", repo: "o/r", results: [{ ideaId: "a", title: "Alpha, rewritten", fingerprint: "f2", issue: issue(7) }] } });
		show([idea()]);

		await userEvent.click(screen.getByRole("button", { name: "Create issue" }));
		await userEvent.click(await screen.findByRole("button", { name: "Create" }));

		const dialog = screen.getByRole("dialog");
		await waitFor(() => expect(dialog).toHaveTextContent("Alpha, rewritten"));
		expect(dialog).toHaveTextContent("nothing was published");
		await userEvent.click(screen.getByRole("button", { name: "Create" }));

		await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
		expect(sent(2)).toEqual({ ideaIds: ["a"], preview: false, fingerprints: { a: "new" } });
	});

	it("shows why issues cannot be created", async () => {
		postMock.mockResolvedValue(failure("PLANNING_NO_TRACKER", "raw"));
		show([idea()]);

		await userEvent.click(screen.getByRole("button", { name: "Create issue" }));

		expect(await screen.findByRole("alert")).toHaveTextContent("no issue tracker");
		expect(screen.getByRole("button", { name: "Create issue" })).toBeEnabled();
	});
});
