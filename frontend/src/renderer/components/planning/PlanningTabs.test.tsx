import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { PlanningTabs } from "./PlanningTabs";

const h = vi.hoisted(() => ({ navigate: vi.fn(), params: {} as { ideaId?: string } }));

vi.mock("../../lib/api-client", async (importOriginal) => ({
	...(await importOriginal<typeof import("../../lib/api-client")>()),
	apiClient: { GET: vi.fn(async () => ({ data: { idea: { id: "i1", title: "Voice / dictation" } } })) },
}));
vi.mock("@tanstack/react-router", async (importOriginal) => ({
	...(await importOriginal<typeof import("@tanstack/react-router")>()),
	useNavigate: () => h.navigate,
	useParams: () => h.params,
}));

const panel = { to: "/projects/$projectId/planning", params: { projectId: "app" } };

function show() {
	const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
	return render(
		<QueryClientProvider client={client}>
			<PlanningTabs projectId="app" />
		</QueryClientProvider>,
	);
}

beforeEach(() => {
	h.navigate.mockClear();
	h.params = {};
});

describe("planning tabs", () => {
	it("shows Planning as the selected tab when no document is open", () => {
		show();
		expect(screen.getAllByRole("tab")).toHaveLength(1);
		expect(screen.getByRole("tab", { name: "Planning" })).toHaveAttribute("aria-selected", "true");
	});

	it("opens the document as a tab beside a dimmed Planning tab", async () => {
		h.params = { ideaId: "i1" };
		show();
		expect(await screen.findByRole("tab", { name: "Voice / dictation.md" })).toHaveAttribute("aria-selected", "true");
		expect(screen.getByRole("tab", { name: "Planning" })).toHaveAttribute("aria-selected", "false");
	});

	it("goes back to the panel from Planning and closes the document with its X, by keyboard too", async () => {
		const user = userEvent.setup();
		h.params = { ideaId: "i1" };
		show();
		await user.click(screen.getByRole("tab", { name: "Planning" }));
		expect(h.navigate).toHaveBeenLastCalledWith(panel);
		h.navigate.mockClear();
		const close = await screen.findByRole("button", { name: "Close Voice / dictation.md" });
		close.focus();
		await user.keyboard("{Enter}");
		expect(h.navigate).toHaveBeenLastCalledWith(panel);
	});
});
