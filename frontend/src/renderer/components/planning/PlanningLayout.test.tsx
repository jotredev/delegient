// Planning asks about the issues of its ideas for as long as it is open.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, render } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { PlanningLayout } from "./PlanningLayout";

const { GET } = vi.hoisted(() => ({ GET: vi.fn() }));
vi.mock("../../lib/api-client", async (original) => ({
	...(await original<typeof import("../../lib/api-client")>()),
	apiClient: { GET },
}));
vi.mock("../PageTopbar", () => ({ PageTopbar: () => null }));
vi.mock("./PlanningChatList", () => ({ PlanningChatList: () => null }));

const issue = { provider: "github", repo: "o/r", number: 7, url: "https://github.com/o/r/issues/7", closedAt: null as string | null };
let ideas: Array<Record<string, unknown>>;

const pass = (minutes: number) => act(() => vi.advanceTimersByTimeAsync(minutes * 60_000));

beforeEach(() => {
	vi.useFakeTimers();
	GET.mockReset().mockImplementation(async () => ({ data: { ideas: structuredClone(ideas) } }));
});
afterEach(() => vi.useRealTimers());

function open() {
	const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
	render(
		<QueryClientProvider client={client}>
			<PlanningLayout projectId="p1">
				<p>screen</p>
			</PlanningLayout>
		</QueryClientProvider>,
	);
}

describe("planning issue check", () => {
	it("keeps asking while an idea has an open issue, whatever its card shows", async () => {
		ideas = [{ id: "a", status: "needs_you", pendingQuestions: 1, issue }];
		open();
		await pass(0);
		expect(GET).toHaveBeenCalledTimes(1);
		await pass(3);
		expect(GET).toHaveBeenCalledTimes(2);

		ideas = [{ id: "a", status: "done", pendingQuestions: 0, issue: { ...issue, closedAt: "2026-12-30T00:00:00Z" } }];
		await pass(3);
		expect(GET).toHaveBeenCalledTimes(3);
		await pass(9);
		expect(GET).toHaveBeenCalledTimes(3);
	});

	it("does not ask when no idea has an issue", async () => {
		ideas = [{ id: "a", status: "ready", issue: null }];
		open();
		await pass(9);
		expect(GET).toHaveBeenCalledTimes(1);
	});
});
