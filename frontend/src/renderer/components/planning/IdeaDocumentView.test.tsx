import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { planningQueryRoot } from "../../lib/planning-query";
import { TooltipProvider } from "../ui/tooltip";
import { forgetIdeaDrafts, IdeaDocumentView } from "./IdeaDocumentView";

const { GET, POST, PATCH, DELETE, planningDocument, writeText } = vi.hoisted(() => ({
	GET: vi.fn(),
	POST: vi.fn(),
	PATCH: vi.fn(),
	DELETE: vi.fn(),
	planningDocument: vi.fn(async (_request: unknown) => ({ done: true })),
	writeText: vi.fn(async (_text: string) => undefined),
}));
vi.mock("../../lib/api-client", async (original) => ({
	...(await original<typeof import("../../lib/api-client")>()),
	apiClient: { GET, POST, PATCH, DELETE },
}));
vi.mock("../../lib/bridge", async (original) => {
	const actual = await original<typeof import("../../lib/bridge")>();
	return { ...actual, aoBridge: { ...actual.aoBridge, planningDocument, clipboard: { ...actual.aoBridge.clipboard, writeText } } };
});
vi.mock("../MarkdownEditor", () => ({
	MarkdownEditor: ({ value, onChange }: { value: string; onChange: (value: string) => void }) => (
		<textarea aria-label="editor" defaultValue={value} onChange={(event) => onChange(event.target.value)} />
	),
}));
const launched = vi.fn();
vi.mock("./IdeaLaunchActions", () => ({
	IdeaLaunchActions: (props: { ideas: { id: string }[]; layout: string }) => {
		launched(props.ideas.map((idea) => idea.id), props.layout);
		return null;
	},
}));

const body = "# Dictado por voz\n\nHablar en lugar de escribir.\n\n## Decidido\n\n- Sí\n\n## Cómo se sabrá que está bien\n\n- Dictar un minuto";
const document_ = "# Dictado por voz\n\nHablar en lugar de escribir.\n\n## Decidido\n\n- Sí\n\n## Falta decidir\n\n- ¿Qué hacemos con el audio?\n  - Borrarlo\n\n## Cómo se sabrá que está bien\n\n- Dictar un minuto\n";

function ideaFixture(over: Record<string, unknown> = {}) {
	return {
		id: "idea-1",
		projectId: "p1",
		chatSessionId: "p1-1",
		title: "Dictado por voz",
		summary: "",
		status: "ready",
		version: 4,
		body,
		document: document_,
		questions: [{ id: "q1", text: "¿Qué hacemos con el audio?", options: ["Borrarlo"], answer: "", answeredAt: null, askedAt: "2026-12-30T00:00:00Z" }],
		pendingQuestions: 1,
		...over,
	};
}

let current = ideaFixture();

function renderView() {
	const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
	const view = render(
		<QueryClientProvider client={client}>
			<TooltipProvider>
				<IdeaDocumentView projectId="p1" ideaId="idea-1" />
			</TooltipProvider>
		</QueryClientProvider>,
	);
	return { ...view, client, refresh: () => client.invalidateQueries({ queryKey: planningQueryRoot }) };
}

beforeEach(() => {
	vi.clearAllMocks();
	forgetIdeaDrafts();
	current = ideaFixture();
	GET.mockImplementation(async (path: string) => {
		if (path === "/api/v1/planning/ideas/{ideaId}") return { data: { idea: current } };
		if (path === "/api/v1/planning/ideas/{ideaId}/versions") {
			return { data: { versions: [
				{ version: 4, body, title: "Dictado por voz", summary: "", author: "agent", createdAt: "2026-12-30T10:00:00Z" },
				{ version: 3, body: "# Viejo", title: "Dictado por voz", summary: "", author: "user", createdAt: "2026-12-29T10:00:00Z" },
			] } };
		}
		return { data: undefined };
	});
	PATCH.mockImplementation(async () => ({ data: { idea: current } }));
	POST.mockImplementation(async () => ({ data: { idea: current } }));
	DELETE.mockImplementation(async () => ({ data: { idea: current } }));
});

describe("IdeaDocumentView", () => {
	it("reads the document with its status, version and pending questions in place", async () => {
		renderView();
		expect(await screen.findByRole("heading", { name: /Dictado por voz/ })).toBeInTheDocument();
		expect(screen.getByRole("button", { name: /Version 4/ })).toBeInTheDocument();
		expect(screen.getByText("Ready")).toBeInTheDocument();
		const headings = screen.getAllByRole("heading", { level: 2 }).map((heading) => heading.textContent);
		expect(headings).toEqual(["Decidido", "Falta decidir", "Cómo se sabrá que está bien"]);
		expect(screen.getByText("¿Qué hacemos con el audio?")).toBeInTheDocument();
		expect(launched).toHaveBeenLastCalledWith(["idea-1"], "panel");
	});

	it("says so when the idea belongs to another project", async () => {
		current = ideaFixture({ projectId: "other" });
		renderView();
		expect(await screen.findByRole("alert")).toBeInTheDocument();
		expect(screen.queryByText("Hablar en lugar de escribir.")).not.toBeInTheDocument();
	});

	it("says what the delete button does", async () => {
		renderView();
		(await screen.findByRole("button", { name: "Delete question" })).focus();
		expect(await screen.findByRole("tooltip")).toHaveTextContent("Delete question");
	});

	it("hands over the version being read, then the current one again", async () => {
		const user = userEvent.setup();
		renderView();
		await user.click(await screen.findByRole("button", { name: /Version 4/ }));
		await user.click((await screen.findAllByRole("menuitem"))[1]);
		for (const action of ["Download", "Open in another app", "Copy Markdown"]) {
			await user.click(screen.getByRole("button", { name: "Download or open" }));
			await user.click(await screen.findByRole("menuitem", { name: new RegExp(action) }));
		}
		expect(planningDocument.mock.calls.map(([request]) => request)).toEqual(
			["save", "open"].map((action) => ({ action, ideaId: "idea-1", title: "Dictado por voz", content: "# Viejo" })),
		);
		expect(writeText).toHaveBeenLastCalledWith("# Viejo");

		await user.click(screen.getByRole("button", { name: "Back to current" }));
		await user.click(screen.getByRole("button", { name: "Download or open" }));
		await user.click(await screen.findByRole("menuitem", { name: /Copy Markdown/ }));
		expect(writeText).toHaveBeenLastCalledWith(document_);
	});

	it("answers, removes and adds questions", async () => {
		const user = userEvent.setup();
		renderView();
		await user.click(await screen.findByRole("button", { name: "Borrarlo" }));
		expect(POST).toHaveBeenCalledWith("/api/v1/planning/ideas/{ideaId}/questions/{questionId}/answer", {
			params: { path: { ideaId: "idea-1", questionId: "q1" } },
			body: { answer: "Borrarlo" },
		});
		await user.type(screen.getByRole("textbox", { name: "Your answer" }), "Guardarlo un día{Enter}");
		expect(POST).toHaveBeenLastCalledWith(expect.stringContaining("/answer"), expect.objectContaining({ body: { answer: "Guardarlo un día" } }));
		const remove = screen.getByRole("button", { name: "Delete question" });
		expect(remove).toHaveClass("hover:text-destructive");
		await user.click(remove);
		expect(DELETE).not.toHaveBeenCalled();
		await user.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Cancel" }));
		expect(DELETE).not.toHaveBeenCalled();
		await user.click(remove);
		const dialog = screen.getByRole("dialog");
		expect(dialog).toHaveTextContent("¿Qué hacemos con el audio?");
		await user.click(within(dialog).getByRole("button", { name: "Delete question" }));
		await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
		expect(DELETE).toHaveBeenCalledWith("/api/v1/planning/ideas/{ideaId}/questions/{questionId}", {
			params: { path: { ideaId: "idea-1", questionId: "q1" } },
		});
		await user.click(screen.getByRole("button", { name: "Add a question" }));
		await user.type(screen.getByRole("textbox", { name: "New question" }), "¿Y el idioma?{Enter}");
		expect(POST).toHaveBeenLastCalledWith("/api/v1/planning/ideas/{ideaId}/questions", {
			params: { path: { ideaId: "idea-1" } },
			body: { text: "¿Y el idioma?" },
		});
	});

	it("edits the body as Markdown, never the pending questions, and saves over the version read", async () => {
		const user = userEvent.setup();
		renderView();
		await user.click(await screen.findByRole("radio", { name: "Markdown" }));
		const editor = screen.getByRole("textbox", { name: "editor" });
		expect(editor).toHaveValue(body);
		await user.type(editor, "!");
		await user.click(screen.getByRole("button", { name: "Save" }));
		expect(PATCH).toHaveBeenCalledWith("/api/v1/planning/ideas/{ideaId}", {
			params: { path: { ideaId: "idea-1" } },
			body: { version: 4, body: `${body}!` },
		});
	});

	it("warns when the agent saves while the person is editing and keeps what they wrote", async () => {
		const user = userEvent.setup();
		const view = renderView();
		await user.click(await screen.findByRole("radio", { name: "Markdown" }));
		await user.type(screen.getByRole("textbox", { name: "editor" }), " mío");
		current = ideaFixture({ version: 5, body: "del agente", document: "del agente\n" });
		await view.refresh();
		const warning = await screen.findByRole("alert");
		expect(warning).toHaveTextContent("The agent saved changes");
		expect(screen.getByRole("textbox", { name: "editor" })).toHaveValue(`${body} mío`);
		await user.click(within(warning).getByRole("button", { name: "Save my text" }));
		expect(PATCH).toHaveBeenLastCalledWith("/api/v1/planning/ideas/{ideaId}", {
			params: { path: { ideaId: "idea-1" } },
			body: { version: 5, body: `${body} mío` },
		});
	});

	it("keeps the text when the daemon refuses a stale save", async () => {
		const user = userEvent.setup();
		PATCH.mockResolvedValueOnce({ error: { code: "PLANNING_IDEA_CONFLICT", message: "stale" } });
		renderView();
		await user.click(await screen.findByRole("radio", { name: "Markdown" }));
		await user.type(screen.getByRole("textbox", { name: "editor" }), " mío");
		current = ideaFixture({ version: 5, body: "del agente", document: "del agente\n" });
		await user.click(screen.getByRole("button", { name: "Save" }));
		expect(await screen.findByRole("alert")).toHaveTextContent("The agent saved changes");
		expect(screen.getByRole("textbox", { name: "editor" })).toHaveValue(`${body} mío`);
	});

	it("keeps an unsaved draft after leaving and coming back", async () => {
		const user = userEvent.setup();
		const first = renderView();
		await user.click(await screen.findByRole("radio", { name: "Markdown" }));
		await user.type(screen.getByRole("textbox", { name: "editor" }), " pendiente");
		first.unmount();
		renderView();
		expect(await screen.findByRole("textbox", { name: "editor" })).toHaveValue(`${body} pendiente`);
	});

	it.each([
		["Download .md", "save"],
		["Open in another app", "open"],
		["Show in Finder", "reveal"],
	])("%s hands over exactly the document on screen", async (label, action) => {
		const user = userEvent.setup();
		renderView();
		await user.click(await screen.findByRole("button", { name: "Download or open" }));
		await user.click(await screen.findByRole("menuitem", { name: new RegExp(label.replace(".", "\\.").replace("Finder", ".+")) }));
		await waitFor(() => expect(planningDocument).toHaveBeenCalledWith({ action, ideaId: "idea-1", title: "Dictado por voz", content: document_ }));
	});

	it("says in the menu that opening and showing use a copy", async () => {
		const user = userEvent.setup();
		renderView();
		await user.click(await screen.findByRole("button", { name: "Download or open" }));
		expect(screen.getByRole("menu")).toHaveTextContent("Open and show use a copy: edits there don't come back to Delegient.");
	});

	it("copies the Markdown", async () => {
		const user = userEvent.setup();
		renderView();
		await user.click(await screen.findByRole("button", { name: "Download or open" }));
		await user.click(await screen.findByRole("menuitem", { name: "Copy Markdown" }));
		expect(writeText).toHaveBeenCalledWith(document_);
	});

	it("shows an earlier version and restores it", async () => {
		const user = userEvent.setup();
		renderView();
		await user.click(await screen.findByRole("button", { name: /Version 4/ }));
		const items = await screen.findAllByRole("menuitem");
		await user.click(items[1]);
		expect(await screen.findByRole("heading", { name: /Viejo/ })).toBeInTheDocument();
		await user.click(screen.getByRole("button", { name: "Restore this version" }));
		expect(PATCH).toHaveBeenCalledWith("/api/v1/planning/ideas/{ideaId}", {
			params: { path: { ideaId: "idea-1" } },
			body: { version: 4, title: "Dictado por voz", summary: "", body: "# Viejo" },
		});
	});
});
