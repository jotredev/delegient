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
const inProgress = (target: "orchestrator" | "worker", sessionId: string) =>
	idea({ status: "running", launches: [{ id: "l", target, sessionId, integratedAt: null, createdAt: "2026-12-30T00:00:00Z" }] });
const question = { id: "q", text: "Which color?", options: [], answer: "", askedAt: "2026-12-30T00:00:00Z", answeredAt: null };

const failure = (code: string, message: string) => ({ error: { code, message }, response: { status: 409 } });
const preview = (result: object = { fingerprint: "a1" }) => ({
	data: { provider: "github", repo: "o/r", results: [{ ideaId: "a", title: "Alpha", ...result }] },
});
const opened = { data: { target: "orchestrator", sessionId: "p-9" } };

function show(shown: PlanningIdea, layout: "card" | "panel" = "card") {
	const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
	return render(
		<QueryClientProvider client={client}>
			<IdeaLaunchActions idea={shown} layout={layout} />
		</QueryClientProvider>,
	);
}

const toSession = { to: "/projects/$projectId/sessions/$sessionId", params: { projectId: "p", sessionId: "p-9" } };
const launches = () => postMock.mock.calls.filter(([path]) => path.endsWith("/planning/launch")).map(([, options]) => options.body);
const published = () => postMock.mock.calls.filter(([path]) => path.endsWith("/planning/issues")).map(([, options]) => options.body);

/** Answers each endpoint in turn, repeating its last answer. */
function answer({ issues = [preview()], launch = [opened] }: { issues?: unknown[]; launch?: unknown[] } = {}) {
	const next = (answers: unknown[]) => (answers.length > 1 ? answers.shift() : answers[0]);
	postMock.mockImplementation(async (path: string) => {
		const value = next(path.endsWith("/planning/issues") ? issues : launch);
		if (value instanceof Error) throw value;
		return value;
	});
}

async function choose(name: RegExp) {
	await userEvent.click(screen.getByRole("button", { name: "Launch" }));
	await userEvent.click(await screen.findByRole("menuitem", { name }));
}
const orchestrator = /With an orchestrator/;
const worker = /With a worker/;

beforeEach(() => {
	postMock.mockReset();
	navigateMock.mockReset();
	getMock.mockReset().mockResolvedValue({ data: { ideas: [] } });
});

describe("IdeaLaunchActions", () => {
	it.each(["card", "panel"] as const)("asks every time who takes the plan, from the %s", async (layout) => {
		answer();
		show(idea({ issue: issue(7) }), layout);

		await userEvent.click(screen.getByRole("button", { name: "Launch" }));
		expect(await screen.findByRole("menuitem", { name: orchestrator })).toHaveTextContent("For plans with several parts");
		expect(screen.getByRole("menuitem", { name: worker })).toHaveTextContent("For a short change");
		await userEvent.click(screen.getByRole("menuitem", { name: worker }));
		await waitFor(() => expect(navigateMock).toHaveBeenCalledWith(toSession));

		await choose(orchestrator);
		await waitFor(() => expect(launches()).toHaveLength(2));
		expect(launches()).toMatchObject([
			{ ideaIds: ["a"], target: "worker", requestId: expect.any(String) },
			{ ideaIds: ["a"], target: "orchestrator" },
		]);
		expect(published()).toEqual([]);
	});

	it.each([
		["worker", worker, "A worker starts next."],
		["orchestrator", orchestrator, "An orchestrator opens next."],
	] as const)("confirms the issue before launching with a %s", async (target, item, then) => {
		answer({ issues: [preview(), preview(), preview({ issue: issue(7) })] });
		show(idea());

		await choose(item);
		const dialog = await screen.findByRole("dialog", { name: "Create the issue and launch?" });
		expect(dialog).toHaveTextContent("o/r");
		expect(dialog).toHaveTextContent("Alpha");
		expect(dialog).toHaveTextContent(then);
		expect(launches()).toEqual([]);
		await userEvent.click(screen.getByRole("button", { name: "Create and launch" }));

		await waitFor(() => expect(navigateMock).toHaveBeenCalledWith(toSession));
		expect(published().at(-1)).toEqual({ ideaIds: ["a"], preview: false, fingerprints: { a: "a1" } });
		expect(launches()).toMatchObject([{ target }]);
	});

	it("launches nothing when the issue is cancelled, or not confirmed", async () => {
		answer({ issues: [preview(), preview(), preview({ fingerprint: "a1", error: "boom", errorCode: "PLANNING_ISSUE_UNCONFIRMED" })] });
		show(idea());

		await choose(worker);
		await userEvent.click(await screen.findByRole("button", { name: "Create and launch" }));
		expect(await screen.findByRole("button", { name: "Retry" })).toBeEnabled();
		expect(screen.getByRole("dialog")).toHaveTextContent("It was not confirmed");
		await userEvent.click(screen.getByRole("button", { name: "Cancel" }));

		expect(screen.queryByRole("dialog")).toBeNull();
		expect(launches()).toEqual([]);
	});

	it("uses the issue already created when the launch after it fails", async () => {
		answer({
			issues: [preview(), preview(), preview({ issue: issue(7) })],
			launch: [failure("PLANNING_PROMPT_TOO_LONG", "raw"), opened],
		});
		show(idea());

		await choose(worker);
		await userEvent.click(await screen.findByRole("button", { name: "Create and launch" }));
		expect(await screen.findByRole("alert")).toHaveTextContent("does not fit");
		const asked = published().length;
		await userEvent.click(screen.getByRole("button", { name: "Create and launch" }));

		await waitFor(() => expect(navigateMock).toHaveBeenCalled());
		expect(published()).toHaveLength(asked);
	});

	it("closes without opening anything when the worker waits in line", async () => {
		answer({ launch: [{ data: { target: "worker", queued: true } }] });
		show(idea({ issue: issue(7) }));

		await choose(worker);

		await waitFor(() => expect(launches()).toHaveLength(1));
		await waitFor(() => expect(screen.getByRole("button", { name: "Launch" })).toBeEnabled());
		expect(navigateMock).not.toHaveBeenCalled();
	});

	it("with nowhere to open issues, disables the worker and launches the orchestrator", async () => {
		answer({ issues: [failure("PLANNING_NO_TRACKER", "raw")] });
		show(idea());

		await userEvent.click(screen.getByRole("button", { name: "Launch" }));
		const disabled = await screen.findByRole("menuitem", { name: worker });
		expect(disabled).toHaveAttribute("aria-disabled", "true");
		expect(disabled).toHaveTextContent("no issue tracker");
		await userEvent.click(screen.getByRole("menuitem", { name: orchestrator }));

		await waitFor(() => expect(navigateMock).toHaveBeenCalledWith(toSession));
		expect(screen.queryByRole("dialog")).toBeNull();
	});

	it("repeats the same request after a lost answer", async () => {
		answer({ launch: [new TypeError("Failed to fetch"), opened] });
		show(idea({ issue: issue(7) }));

		await choose(orchestrator);
		expect(await screen.findByRole("alert")).toHaveTextContent("It will not open twice");
		await choose(orchestrator);

		await waitFor(() => expect(navigateMock).toHaveBeenCalled());
		expect(launches()[1].requestId).toBe(launches()[0].requestId);
	});

	it("takes a new request id after a refusal", async () => {
		answer({ launch: [failure("PLANNING_IDEA_IMPLEMENTED", "Already implemented"), opened] });
		show(idea({ issue: issue(7) }));

		await choose(orchestrator);
		expect(await screen.findByRole("alert")).toHaveTextContent("Already implemented");
		await choose(orchestrator);

		await waitFor(() => expect(navigateMock).toHaveBeenCalled());
		expect(launches()[1].requestId).not.toBe(launches()[0].requestId);
	});

	it("keeps the request while the start is under way, and drops it once it is over", async () => {
		answer({ launch: [failure("CLIENT_REQUEST_INCOMPLETE", "incomplete"), failure("PLANNING_START_FAILED", "failed"), opened] });
		show(idea({ issue: issue(7) }));

		await choose(orchestrator);
		expect(await screen.findByRole("alert")).toHaveTextContent("The plan is still starting");
		await choose(orchestrator);
		expect(await screen.findByRole("alert")).toHaveTextContent("The previous start did not finish");
		await choose(orchestrator);

		await waitFor(() => expect(navigateMock).toHaveBeenCalled());
		const ids = launches().map((body) => body.requestId);
		expect(ids[1]).toBe(ids[0]);
		expect(ids[2]).not.toBe(ids[1]);
	});

	it("says what is still to decide before launching", async () => {
		answer();
		show(idea({ status: "needs_you", issue: issue(7), pendingQuestions: 1, questions: [question] }), "panel");

		await choose(orchestrator);
		expect(screen.getByRole("dialog")).toHaveTextContent("Which color?");
		expect(launches()).toEqual([]);
		await userEvent.click(screen.getByRole("button", { name: "Open anyway" }));

		await waitFor(() => expect(navigateMock).toHaveBeenCalledWith(toSession));
	});

	it("says it in the issue confirmation when the plan has no issue yet", async () => {
		answer();
		show(idea({ status: "needs_you", pendingQuestions: 1, questions: [question] }), "panel");

		await choose(worker);

		expect(await screen.findByRole("dialog")).toHaveTextContent("Still to be decided:Which color?");
	});

	it.each([
		["orchestrator", "View orchestrator"],
		["worker", "View worker"],
	] as const)("opens the %s at work instead of launching again", async (target, name) => {
		show(inProgress(target, "p-9"));

		expect(screen.queryByRole("button", { name: "Launch" })).toBeNull();
		expect(screen.queryByRole("button", { name: "Create issue" })).toBeNull();
		await userEvent.click(screen.getByRole("button", { name }));

		expect(navigateMock).toHaveBeenCalledWith(toSession);
		expect(postMock).not.toHaveBeenCalled();
	});

	it.each(["queued", "done"] as const)("offers nothing for a %s plan", (status) => {
		show(idea({ status }), "panel");
		expect(screen.queryByRole("button")).toBeNull();
	});

	it("shows the new preview and asks again when what would be published changed", async () => {
		answer({
			issues: [
				preview({ fingerprint: "old" }),
				{ data: { ...preview({ title: "Alpha, rewritten", fingerprint: "new" }).data, changed: true } },
				preview({ issue: issue(7) }),
			],
		});
		show(idea());

		await userEvent.click(screen.getByRole("button", { name: "Create issue" }));
		await userEvent.click(await screen.findByRole("button", { name: "Create" }));

		const dialog = screen.getByRole("dialog");
		await waitFor(() => expect(dialog).toHaveTextContent("Alpha, rewritten"));
		expect(dialog).toHaveTextContent("nothing was published");
		await userEvent.click(screen.getByRole("button", { name: "Create" }));

		await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
		expect(published().at(-1)).toEqual({ ideaIds: ["a"], preview: false, fingerprints: { a: "new" } });
		expect(launches()).toEqual([]);
	});

	it("shows why an issue cannot be created", async () => {
		answer({ issues: [failure("PLANNING_NO_TRACKER", "raw")] });
		show(idea());

		await userEvent.click(screen.getByRole("button", { name: "Create issue" }));

		expect(await screen.findByRole("alert")).toHaveTextContent("no issue tracker");
		expect(screen.getByRole("button", { name: "Create issue" })).toBeEnabled();
	});
});
