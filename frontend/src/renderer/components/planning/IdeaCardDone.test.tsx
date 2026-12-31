import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { expect, it, vi } from "vitest";
import { TooltipProvider } from "@/components/ui/tooltip";
import { IdeasWall } from "./IdeasWall";

const h = vi.hoisted(() => ({ ideas: [] as Array<Record<string, unknown>>, post: vi.fn(), del: vi.fn() }));

vi.mock("@tanstack/react-router", () => ({ useNavigate: () => vi.fn() }));
vi.mock("../../lib/api-client", async (importOriginal) => ({
	...(await importOriginal<typeof import("../../lib/api-client")>()),
	apiClient: { GET: vi.fn(async () => ({ data: { ideas: h.ideas } })), POST: h.post, DELETE: h.del },
}));

const idea = (id: string) => ({
	id,
	projectId: "app",
	title: id,
	summary: "",
	status: "idea",
	doneAt: null,
	questions: [],
	chatTitle: "",
	updatedAt: "2026-12-30T15:00:00Z",
});

it("marks an idea done from its card and undoes it", async () => {
	h.ideas = [idea("Alpha"), idea("Beta")];
	// The daemon saves what it is told, and the next read says so.
	const save = (done: boolean) => async (_path: string, { params }: { params: { path: { ideaId: string } } }) => {
		h.ideas = h.ideas.map((item) =>
			item.id === params.path.ideaId ? { ...item, status: done ? "done" : "idea", doneAt: done ? "2026-12-30T16:00:00Z" : null } : item,
		);
		return { data: {} };
	};
	h.post.mockImplementation(save(true));
	h.del.mockImplementation(save(false));
	const user = userEvent.setup();
	render(
		<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
			<TooltipProvider>
				<IdeasWall projectId="app" />
			</TooltipProvider>
		</QueryClientProvider>,
	);
	const card = () => screen.queryByRole("article", { name: "Alpha" });
	const choose = async (item: string) => {
		await user.click(screen.getByRole("button", { name: "Options for Alpha" }));
		await user.click(await screen.findByRole("menuitem", { name: item }));
	};
	const toDone = { params: { path: { ideaId: "Alpha" } } };

	await screen.findByRole("article", { name: "Alpha" });
	await choose("Mark as done");
	// It leaves the open ideas for the list kept behind the button.
	const show = await screen.findByRole("button", { name: "Show 1 done" });
	expect(h.post).toHaveBeenCalledWith("/api/v1/planning/ideas/{ideaId}/done", toDone);
	await waitFor(() => expect(card()).toBeNull());
	await user.click(show);
	expect(card()).toBeInTheDocument();

	await choose("Unmark as done");
	await waitFor(() => expect(screen.queryByRole("button", { name: /done$/ })).toBeNull());
	expect(h.del).toHaveBeenCalledWith("/api/v1/planning/ideas/{ideaId}/done", toDone);
	expect(card()).toBeInTheDocument();
});
