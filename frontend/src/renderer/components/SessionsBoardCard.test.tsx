import { readFileSync } from "node:fs";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { displayStatusPresentation, type DisplayStatus } from "@aoagents/product-ui";
import { appI18n } from "../i18n";
import { workerNextStep, workerPillView } from "../lib/workflow-presentation";
import type { WorkspaceSession } from "../types/workspace";
import { BoardSessionCardAdapter } from "./SessionsBoardAdapters";
import { TooltipProvider } from "./ui/tooltip";
import { WorkflowStatusPill } from "./workflow/WorkflowStatusPill";

vi.mock("../hooks/useSessionScmSummary", () => ({ useSessionScmSummary: () => ({ data: undefined }) }));

afterEach(() => cleanup());

const t = appI18n.t.bind(appI18n);

const base: WorkspaceSession = {
	id: "s1",
	workspaceId: "p1",
	workspaceName: "acme/web",
	title: "Login flow",
	provider: "claude-code",
	status: "working",
	kanbanColumn: "building",
	updatedAt: "2026-10-24T00:00:00Z",
	prs: [],
};

// The reviewer's own card carries these on the map; the board has no such card.
const REVIEWER_STATUSES: DisplayStatus[] = ["Review failed", "Retrying review", "Review cancelled"];
const statuses = (Object.keys(displayStatusPresentation) as DisplayStatus[]).filter((s) => !REVIEWER_STATUSES.includes(s));

const openPR = { number: 128, url: "https://github.com/acme/web/pull/128", state: "open" } as WorkspaceSession["prs"][number];

function renderCard(overrides: Partial<WorkspaceSession> = {}, props: Partial<React.ComponentProps<typeof BoardSessionCardAdapter>> = {}) {
	const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
	return render(
		<QueryClientProvider client={queryClient}>
			<TooltipProvider>
				<BoardSessionCardAdapter onOpen={() => undefined} session={{ ...base, ...overrides }} {...props} />
			</TooltipProvider>
		</QueryClientProvider>,
	);
}

const pillHTML = (root: ParentNode) => root.querySelector("[data-workflow-status]")?.outerHTML;

describe("board card status pill", () => {
	it.each(statuses)("shows %s with the map's label, glyph and tone", (displayStatus) => {
		const view = workerPillView({ state: "working", displayStatus, activeAfterIntegration: false });
		const map = render(<WorkflowStatusPill label={t(view.labelKey)} view={view} />);
		const expected = pillHTML(map.container);
		map.unmount();

		const { container } = renderCard({ displayStatus });
		expect(pillHTML(container)).toBe(expected);
	});

	// The three exceptions to «as on the map»: the board keeps the real state, drawn from the shared table.
	it.each(REVIEWER_STATUSES)("keeps %s on the board, which has no reviewer card", (displayStatus) => {
		const presentation = displayStatusPresentation[displayStatus];
		const shared = render(<WorkflowStatusPill label={t(presentation.labelKey as never)} view={presentation} />);
		const expected = pillHTML(shared.container);
		shared.unmount();

		const { container } = renderCard({ displayStatus });
		expect(pillHTML(container)).toBe(expected);
	});
});

describe("board card next step", () => {
	const nextLine = (root: ParentNode) => root.querySelector("[data-workflow-next]");

	it.each(statuses)("follows the map's rule for %s", (displayStatus) => {
		const next = workerNextStep(
			{ state: "working", displayStatus, activeAfterIntegration: false, pr: null },
			null,
		);
		const { container } = renderCard({ displayStatus, issueId: "github:acme/web#98" });
		if (!next) {
			expect(nextLine(container)).toBeNull();
			return;
		}
		expect(nextLine(container)).toHaveTextContent(t(next.key, next.values));
		expect(nextLine(container)).toHaveAttribute("data-workflow-next", next.tone);
	});

	it.each(["Review failed", "Review cancelled"])("says nothing under %s, which «waiting for review» would contradict", (displayStatus) => {
		const { container } = renderCard({ displayStatus });
		expect(nextLine(container)).toBeNull();
	});

	it("says the review is awaited while it is being retried", () => {
		const { container } = renderCard({ displayStatus: "Retrying review" });
		expect(nextLine(container)).toHaveTextContent(t("workflow.next.review"));
	});

	it("does not promise a PR to a task without an issue", () => {
		const { container } = renderCard({ displayStatus: "Idle" });
		expect(nextLine(container)).toBeNull();
	});

	it("says nothing about a missing PR once there is one", () => {
		const { container } = renderCard({ displayStatus: "Idle", issueId: "github:acme/web#98", prs: [openPR] });
		expect(nextLine(container)).toBeNull();
	});

	it("says nothing while the status is still being checked", () => {
		const { container } = renderCard({ displayStatus: "Fixing CI failures", statusReadiness: "checking" });
		expect(nextLine(container)).toBeNull();
	});
});

describe("board card layout", () => {
	// Sizes are measured in e2e/board-card-layout.spec.ts; this holds what jsdom can see.
	it("keeps the time visible beside a pinned Archive on a merged PR", () => {
		const { container } = renderCard(
			{ displayStatus: "Merged", status: "merged" },
			{ onTerminate: () => undefined },
		);
		const archive = screen.getByRole("button", { name: /^Archive / });
		const time = container.querySelector("[data-board-card-top] [title]")!.parentElement!;
		expect(time.parentElement).toHaveClass("flex");
		expect(time.parentElement).not.toHaveClass("grid");
		expect(time.parentElement!.contains(archive)).toBe(true);
		expect(time.contains(archive)).toBe(false);
		expect(time.className).not.toContain("opacity-0");
	});

	it("puts only the pill and the time on top, then chips, next step, progress and footer", () => {
		const { container } = renderCard(
			{ displayStatus: "Fixing CI failures", issueId: "github:acme/web#98", taskType: "feat", prs: [openPR], branch: "feat/login" },
			{ memory: { rssBytes: 1_400_000_000, cpuPercent: 0 } as never },
		);
		const top = container.querySelector("[data-board-card-top]")!;
		expect(top.querySelector("[data-workflow-status]")).not.toBeNull();
		expect(top.querySelector('[data-testid="session-task-type"]')).toBeNull();
		expect(top.querySelector('[data-testid="session-resource"]')).toBeNull();
		expect(top).toHaveClass("flex-wrap");

		const chips = container.querySelector("[data-board-card-chips]")!;
		expect([...chips.querySelectorAll("[data-board-ref-chip]")].map((chip) => chip.textContent)).toEqual([
			"#98",
			expect.stringContaining("PR #128"),
			"Feature",
		]);
		expect(screen.getByRole("link", { name: /PR #128/ })).toHaveAttribute("href", openPR.url);

		const footer = container.querySelector("[data-board-card-footer]")!;
		expect(footer.querySelector("[data-workflow-footer]")).toHaveTextContent("Claude Code");
		expect(footer.querySelector('[data-testid="session-resource"]')).not.toBeNull();
		expect(footer).toHaveClass("flex-wrap");

		const order = [top, chips, container.querySelector("[data-workflow-next]")!, container.querySelector(".sb-mini-progress")!, footer];
		for (let i = 1; i < order.length; i++) {
			expect(order[i - 1]!.compareDocumentPosition(order[i]!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
		}
	});

	it("shows the progress bar only while working, as the map does", () => {
		expect(renderCard({ displayStatus: "Working" }).container.querySelector(".sb-mini-progress")).not.toBeNull();
		cleanup();
		expect(renderCard({ displayStatus: "Reviewing" }).container.querySelector(".sb-mini-progress")).toBeNull();
	});

	it("keeps the people of a shared session out of the top line", () => {
		const { container } = renderCard(
			{ cloud: { orgId: "org" } },
			{ me: "me", participants: [{ userId: "v", name: "Vaanya", present: true, state: "idle" }] },
		);
		expect(container.querySelector("[data-board-card-top] [data-session-people]")).toBeNull();
		expect(container.querySelector("[data-session-people]")).not.toBeNull();
	});
});

describe("board card pointer", () => {
	it("does not react to hover or press, like the map's card, and shows keyboard focus with the ring", () => {
		const { container } = renderCard({ displayStatus: "Working" }, { onTerminate: () => undefined });
		const card = container.querySelector('[data-testid="board-session-card"]')!;
		expect(card.className).toContain("cursor-pointer");
		expect(card.className).not.toMatch(/hover:|focus-within:|active:|transition/);
		expect(card.textContent).not.toContain("→");
		expect(screen.getByRole("button", { name: "Login flow" })).toHaveClass("focus-visible:outline-2", "focus-visible:outline-ring");
	});

	// styles.css draws a 4% edge on dark board cards; the Board's override removes it.
	it("has no edge under the dark desktop theme, only on the board", () => {
		const css = readFileSync("src/renderer/components/sessions-board.css", "utf8");
		const override = css.match(/html\[data-new-desktop-ui\] \[data-testid="board"\] \[data-testid="board-session-card"\] \{([^}]*)\}/);
		expect(override?.[1]).toContain("border-color: transparent !important;");
	});

	it("has no pointer styles left for the card", () => {
		const css = readFileSync("src/renderer/components/sessions-board.css", "utf8");
		expect(css).not.toMatch(/board-session-card[^{},]*:(hover|active|focus-within)/);
		expect(css).not.toMatch(/board-session-card"\][^{}]*:is\([^)]*(hover|focus-within)/);
		expect(css).not.toMatch(/sb-lane-glow|sb-card-hover|sb-card-arrow|--mx/);
		expect(readFileSync("src/renderer/components/SessionsBoard.tsx", "utf8")).not.toMatch(/--mx|--my/);
	});
});
