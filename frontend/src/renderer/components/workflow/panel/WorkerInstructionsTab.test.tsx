import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { workflowDemoPlan } from "../../../dev/workflow-demo-fixture";
import { demoDeliveredPrompts } from "../../../dev/workflow-demo-panels";
import { TooltipProvider } from "../../ui/tooltip";

const { prompts, first } = vi.hoisted(() => ({ prompts: vi.fn(), first: vi.fn() }));
vi.mock("../../../lib/workflow-panel-queries", () => ({
	fetchDeliveredPrompts: prompts,
	fetchFirstRequest: first,
	workflowPanelKeys: { prompts: (id: string) => ["pr", id], firstRequest: (id: string) => ["fr", id] },
}));

const workerQueue = vi.hoisted(() => ({ entries: [] as unknown[] }));
vi.mock("../../../hooks/useWorkerQueue", () => ({ useWorkerQueue: () => ({ data: { active: 5, limit: 5, entries: workerQueue.entries } }) }));

import { WorkerInstructionsTab } from "./WorkerInstructionsTab";

const plan = workflowDemoPlan("midflight", "orch");
const nodeOf = (n: number) => plan.nodes.find((node) => node.subIssue.number === n) as (typeof plan.nodes)[number];

type Node = (typeof plan.nodes)[number];

function show(n: number, override?: Partial<Node>) {
	return render(
		<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
			<TooltipProvider>
				<WorkerInstructionsTab node={{ ...nodeOf(n), ...override }} />
			</TooltipProvider>
		</QueryClientProvider>,
	);
}

const rowLabels = () => screen.getAllByTestId("brief-row").map((row) => row.firstElementChild?.textContent);
const task = (over = {}) => ({ createdAt: "2026-12-09T12:00:00Z", id: 1, origin: "orchestrator", role: "task", text: "Haz la cosa", ...over });

beforeEach(() => {
	vi.clearAllMocks();
	prompts.mockImplementation(async (id: string) => demoDeliveredPrompts("midflight", id, Date.now()));
	first.mockResolvedValue(null);
});

describe("WorkerInstructionsTab sections", () => {
	it("shows the six rows in the mockup's order with the orchestrator's text, and the time of the delivered task", async () => {
		show(43);
		await screen.findAllByTestId("brief-row");
		expect(rowLabels()).toEqual(["Goal", "Context", "May touch", "Must not touch", "Criteria", "Delivery"]);
		expect(screen.getAllByTestId("sender-line")[0]).toHaveTextContent(/^OOrchestrator→ Worker · \S/);
		const rows = screen.getAllByTestId("brief-row");
		expect(rows[0]).toHaveTextContent("Guardar la sesión de forma segura y renovar el token 5 minutos antes de que caduque.");
		expect(rows[1]).toHaveTextContent("#41 ya está integrado");
		expect(within(rows[3] as HTMLElement).getAllByRole("listitem")).toHaveLength(2);
		expect(within(rows[4] as HTMLElement).getAllByRole("listitem").map((li) => li.textContent)).toEqual([
			"El token se renueva 5 minutos antes de caducar",
			"El token guardado no se puede leer como texto plano",
			"Cerrar sesión borra el token guardado",
		]);
		expect(rows[4]).not.toHaveTextContent("go test");
		expect(within(rows[5] as HTMLElement).getAllByRole("listitem")).toHaveLength(3);
		expect(screen.queryByTestId("instruction-message")).not.toBeInTheDocument();
	});

	it("shows only the rows the orchestrator wrote, and invents nothing for the rest", async () => {
		show(41, { brief: { body: "", criteria: [], plannedFiles: ["a.go"], goal: "Hacer A", delivery: ["Abrir el PR"], mayTouch: [], context: "  " } });
		await screen.findAllByTestId("brief-row");
		expect(rowLabels()).toEqual(["Goal", "Delivery"]);
	});

	it("strips one pair of backticks around a whole path and keeps anything else as written", async () => {
		show(41, { brief: { body: "", criteria: [], plannedFiles: [], mayTouch: ["`backend/a.go`", "`b` y `c`", "backend/d.go (nuevo)"] } });
		const row = (await screen.findAllByTestId("brief-row"))[0] as HTMLElement;
		expect(within(row).getAllByRole("listitem").map((li) => li.textContent)).toEqual(["backend/a.go", "`b` y `c`", "backend/d.go (nuevo)"]);
	});

	it("keeps the exact text behind a disclosure with a copy button inside each block", async () => {
		const user = userEvent.setup();
		show(43);
		await screen.findAllByTestId("brief-row");
		expect(screen.queryByTestId("exact-text")).not.toBeInTheDocument();
		await user.click(screen.getByRole("button", { name: "See the exact text it received" }));
		const exact = screen.getByTestId("exact-text");
		expect(within(exact).getByText("Delegient rules")).toBeInTheDocument();
		expect(within(exact).getByText("Task")).toBeInTheDocument();
		expect(exact).toHaveTextContent("Never write a secret to disk in plain text.");
		const [copyRules, copyTask] = within(exact).getAllByRole("button", { name: "Copy the text" });
		await user.click(copyRules as HTMLElement);
		const rules = await navigator.clipboard.readText();
		expect(rules).toContain("Never write a secret to disk in plain text.");
		expect(rules).not.toContain("Implementa el sub-issue #43");
		await user.click(copyTask as HTMLElement);
		const copied = await navigator.clipboard.readText();
		expect(copied).toContain("Implementa el sub-issue #43");
		expect(copied).not.toContain("Asegúrate también");
	});

	it("claims nobody and shows no time when the daemon knows neither who sent it nor when", async () => {
		prompts.mockResolvedValue([task({ origin: "", createdAt: "" })]);
		show(41, { brief: { body: "", criteria: [], plannedFiles: [], goal: "Hacer A" } });
		const line = await screen.findByTestId("sender-line");
		expect(line).toHaveTextContent(/^Instructions→ Worker$/);
	});
});

describe("WorkerInstructionsTab corrections", () => {
	it("shows each correction after the brief with who asked, as a numbered list when it is a list", async () => {
		show(43);
		const corrections = await screen.findAllByTestId("correction");
		expect(corrections).toHaveLength(2);
		expect(corrections[0]).toHaveTextContent(/^OOrchestrator→ Worker · \S/);
		expect(corrections[0]).toHaveTextContent("Corrections requested by: Orchestrator");
		const items = within(corrections[0] as HTMLElement).getAllByRole("listitem");
		expect(within(corrections[0] as HTMLElement).getByRole("list").tagName).toBe("OL");
		expect(items.map((li) => li.textContent)).toEqual([
			"Guardar el token en el llavero del sistema, no en texto plano (session_store.go:25).",
			"Añadir un test de renovación con el reloj adelantado.",
		]);
		expect(corrections[0]).toHaveTextContent("Sube los cambios al mismo PR #58.");
		expect(corrections[1]).toHaveTextContent(/^YYou→ Worker/);
		expect(corrections[1]).toHaveTextContent("Corrections requested by: You");
		expect(corrections[1]).toHaveTextContent("Asegúrate también de que cerrar sesión borra el token guardado.");
		expect(within(corrections[1] as HTMLElement).queryByRole("list")).not.toBeInTheDocument();
	});

	it("names the review round of a reviewer's correction, and only the reviewer when the round is not known", async () => {
		prompts.mockResolvedValue([
			task(),
			task({ id: 2, role: "correction", origin: "reviewer", reviewRound: 2, createdAt: "2026-12-09T13:00:00Z", text: "Corrige el test." }),
			task({ id: 3, role: "correction", origin: "reviewer", createdAt: "2026-12-09T14:00:00Z", text: "Corrige otra cosa." }),
		]);
		show(41);
		const corrections = await screen.findAllByTestId("correction");
		expect(corrections).toHaveLength(2);
		expect(corrections[0]).toHaveTextContent("Corrections requested by: Reviewer · round 2");
		expect(corrections[1]).toHaveTextContent("Corrections requested by: Reviewer");
		expect(corrections[1]).not.toHaveTextContent("round");
	});

	it("never invents a round number and omits the asker line when the origin is unknown", async () => {
		prompts.mockResolvedValue([task(), task({ id: 2, role: "correction", origin: "", createdAt: "2026-12-09T13:00:00Z", text: "- Uno\n- Dos" })]);
		show(41);
		const correction = await screen.findByTestId("correction");
		expect(correction).not.toHaveTextContent(/round/i);
		expect(correction).not.toHaveTextContent("requested by");
		expect(correction).toHaveTextContent(/^Instructions→ Worker/);
		expect(within(correction).getAllByRole("listitem")).toHaveLength(2);
	});
});

describe("WorkerInstructionsTab without sections", () => {
	it("renders the delivered text as markdown and says the sub-issue was not written by sections", async () => {
		prompts.mockResolvedValue([task()]);
		show(41, { brief: undefined });
		expect(await screen.findByTestId("instruction-message")).toHaveTextContent("Haz la cosa");
		expect(screen.getByText("This sub-issue was not written by sections: here is the text as is.")).toBeInTheDocument();
		expect(screen.queryAllByTestId("brief-row")).toHaveLength(0);
		expect(screen.getByTestId("sender-line")).toHaveTextContent(/^OOrchestrator→ Worker · \S/);
	});

	it("falls back to the session's first message, saying so, when no prompt was recorded", async () => {
		prompts.mockResolvedValue([]);
		first.mockResolvedValue({ text: "The first message", at: "2026-12-09T12:00:00Z" });
		show(41, { brief: undefined });
		expect(await screen.findByTestId("instruction-message")).toHaveTextContent("The first message");
		expect(screen.getByText("Delegient did not store the exact text of this session: here is its first message.")).toBeInTheDocument();
		expect(screen.queryByTestId("correction")).not.toBeInTheDocument();
	});

	it("says it has no instructions yet for a worker that has not been launched, without asking the daemon", async () => {
		show(44);
		expect(await screen.findByText("It has no instructions yet: the orchestrator writes them when it launches it.")).toBeInTheDocument();
		expect(prompts).not.toHaveBeenCalled();
	});

	it("says it has no instructions when nothing was recorded and there is no first message or brief", async () => {
		prompts.mockResolvedValue([]);
		show(42, { brief: undefined });
		expect(await screen.findByText("It has no instructions yet: the orchestrator writes them when it launches it.")).toBeInTheDocument();
	});

	it("says it could not load them when the read fails", async () => {
		prompts.mockRejectedValue(new Error("boom"));
		show(43);
		expect(await screen.findByText("Could not load the instructions.")).toBeInTheDocument();
	});
});

describe("a worker waiting in the queue", () => {
	const created = workflowDemoPlan("created", "orch");
	const node41 = () => ({ ...(created.nodes.find((n) => n.subIssue.number === 41) as (typeof created.nodes)[number]), brief: undefined });
	beforeEach(() => { workerQueue.entries = []; });
	const renderQueued = () => render(
		<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
			<TooltipProvider><WorkerInstructionsTab node={node41()} projectId="p" /></TooltipProvider>
		</QueryClientProvider>,
	);

	it("shows what it will receive when it starts", () => {
		workerQueue.entries = [{ id: 7, projectId: "p", issueNumber: 41, reason: "capacity", waitingOn: [], position: 1, createdAt: "2026-12-14T09:00:00Z", active: 5, limit: 5, promptPreview: "Build the OAuth endpoints" }];
		renderQueued();
		expect(screen.getByRole("region", { name: "What it will receive when it starts" })).toHaveTextContent("Build the OAuth endpoints");
		expect(screen.queryByText("It has no instructions yet: the orchestrator writes them when it launches it.")).not.toBeInTheDocument();
	});

	it("still says it has no instructions when it is not queued", () => {
		renderQueued();
		expect(screen.getByText("It has no instructions yet: the orchestrator writes them when it launches it.")).toBeInTheDocument();
	});
});
