import { expect, type Locator, type Page, test } from "@playwright/test";
import { installFakeAgent } from "./support/fake-bridge";

// jsdom has no layout, so the Board card's sizes and hit areas are measured here.

/** The card's width in the narrowest columns the Board lays out. */
const NARROW_CARD = 190;

const reviewers = ["octocat", "hubot", "monalisa"].map((reviewerId, index) => ({
	reviewerId,
	count: index === 0 ? 40 : 1,
	links: [],
}));

async function openCard(page: Page, status: string) {
	await installFakeAgent(page, {
		workers: [{ id: "card", title: "Review worker title", status, activity: "idle", issueId: "github:acme/web#98" }],
	});
	const url = "https://github.com/acme/web/pull/12345";
	await page.route("**/api/v1/sessions/card/pr", (route) =>
		route.fulfill({
			contentType: "application/json",
			body: JSON.stringify({
				sessionId: "card",
				linkedPrs: [],
				prs: [
					{
						provider: "github",
						repo: "acme/web",
						number: 12345,
						url,
						htmlUrl: url,
						title: "Chips",
						state: status === "merged" ? "merged" : "open",
						sourceBranch: "session/card",
						targetBranch: "main",
						headSha: "abc",
						author: "octocat",
						additions: 1,
						deletions: 1,
						changedFiles: 1,
						commitCount: 1,
						commits: [],
						labels: [],
						ci: { state: "passing", failingChecks: [], checks: [], autoInjectCI: false },
						review: { decision: "changes_requested", hasUnresolvedHumanComments: true, unresolvedBy: reviewers },
						mergeability: { state: "mergeable", reasons: [], prUrl: url },
						stateChangedAt: new Date().toISOString(),
						updatedAt: new Date().toISOString(),
					},
				],
			}),
		}),
	);
	await page.goto("/#/projects/fake-proj");
	const card = page.locator('[data-testid="board-session-card"][data-session-id="card"]');
	await expect(card.locator('[data-board-ref-chip^="pr-"]')).toContainText("12345");
	return card;
}

const narrow = (card: Locator) =>
	card.evaluate((element, width) => {
		(element as HTMLElement).style.width = `${width}px`;
	}, NARROW_CARD);

/** Points of a chip, inside its rounded corners, where a press would not land on a link. */
const deadPoints = (chip: Locator) =>
	chip.evaluate((element) => {
		element.scrollIntoView({ block: "center" });
		const box = element.getBoundingClientRect();
		const dead: string[] = [];
		for (let x = box.left + 3; x <= box.right - 3; x += 1) {
			for (let y = box.top + 3; y <= box.bottom - 3; y += 2) {
				const link = document.elementFromPoint(x, y)?.closest("a");
				if (!link || (link !== element && !element.contains(link))) {
					dead.push(`${Math.round(x - box.left)},${Math.round(y - box.top)}`);
				}
			}
		}
		return dead.slice(0, 5);
	});

for (const width of ["wide", "narrow"] as const) {
	test(`renderer: the issue and PR chips are links all over, ${width} @BRD`, async ({ page }) => {
		const card = await openCard(page, "changes_requested");
		if (width === "narrow") await narrow(card);

		expect(await deadPoints(card.locator('[data-board-ref-chip="issue"]'))).toEqual([]);
		expect(await deadPoints(card.locator('[data-board-ref-chip^="pr-"]'))).toEqual([]);
		await expect(card.locator("a a")).toHaveCount(0);
	});
}

test("renderer: the chip links take keyboard focus with a visible ring @BRD", async ({ page }) => {
	const card = await openCard(page, "changes_requested");
	const links = [
		card.locator('[data-board-ref-chip="issue"]'),
		card.getByRole("link", { name: /^PR #12345 / }),
		card.getByRole("link", { name: /comments on PR #12345/ }),
	];
	await card.getByRole("button", { name: "Review worker title", exact: true }).focus();
	for (const link of links) {
		// The branch's copy button comes first in the tab order.
		for (let i = 0; i < 4 && !(await link.evaluate((element) => element === document.activeElement)); i++) {
			await page.keyboard.press("Tab");
		}
		await expect(link).toBeFocused();
		await expect(link).toHaveCSS("outline-style", "solid");
		await expect(link).toHaveCSS("outline-width", "2px");
	}
});

test("renderer: a narrow card shows the PR number, avatars and comment count whole @BRD", async ({ page }) => {
	const card = await openCard(page, "changes_requested");
	await narrow(card);

	const cut = await card.locator('[data-board-ref-chip^="pr-"]').evaluate((chip) => {
		const within = chip.getBoundingClientRect();
		const cardBox = chip.closest('[data-testid="board-session-card"]')!.getBoundingClientRect();
		const problems: string[] = [];
		if (within.right > cardBox.right + 0.5) problems.push("chip past the card");
		for (const node of chip.querySelectorAll<HTMLElement>("*")) {
			if (node.closest(".sr-only") || node.closest('[aria-hidden="true"] > *')) continue;
			const box = node.getBoundingClientRect();
			const name = `${node.tagName} ${node.textContent?.trim()}`;
			if (box.right > within.right + 0.5 || box.left < within.left - 0.5 || box.bottom > within.bottom + 0.5) {
				problems.push(`${name} past the chip`);
			}
			if (getComputedStyle(node).overflow === "hidden" && node.scrollWidth > node.clientWidth) problems.push(`${name} truncated`);
		}
		return problems;
	});
	expect(cut).toEqual([]);
	await expect(card.getByRole("link", { name: "42 comments on PR #12345" })).toHaveText("42");
});

/** Where a part sits inside its card. Both are read at once: the board may still be sliding in. */
const within = (part: Locator) =>
	part.evaluate((element) => {
		const outer = element.closest('[data-testid="board-session-card"]')!.getBoundingClientRect();
		const box = element.getBoundingClientRect();
		const half = (value: number) => Math.round(value * 2) / 2;
		return { x: half(box.x - outer.x), y: half(box.y - outer.y), width: half(box.width), height: half(box.height) };
	});
type Box = Awaited<ReturnType<typeof within>>;
const overlaps = (a: Box, b: Box) =>
	a.x < b.x + b.width && b.x < a.x + a.width && a.y < b.y + b.height && b.y < a.y + a.height;

// A merged PR pins Archive beside the time; otherwise it covers the time on hover.
for (const status of ["merged", "changes_requested"]) {
	for (const width of ["wide", "narrow"] as const) {
		test(`renderer: the pill keeps its place beside Archive, ${status}, ${width} @BRD`, async ({ page }) => {
			const card = await openCard(page, status);
			if (width === "narrow") await narrow(card);
			const pill = card.locator("[data-board-pill] [data-workflow-status]");
			const title = card.getByText("Review worker title", { exact: true });
			const archive = card.getByRole("button", { name: /^Archive / });
			const time = card.locator("[data-board-card-top] [title]").last();
			await page.mouse.move(0, 0);
			await expect(archive).toHaveCSS("opacity", status === "merged" ? "1" : "0");
			const before = { pill: await within(pill), title: await within(title) };

			await card.hover({ position: { x: 20, y: 60 } });
			await expect(archive).toHaveCSS("opacity", "1");

			const after = { pill: await within(pill), title: await within(title) };
			expect(after.pill).toEqual(before.pill);
			expect(after.title).toEqual(before.title);
			expect(overlaps(await within(pill), await within(archive))).toBe(false);
			if (status === "merged") {
				await expect(time).toHaveCSS("opacity", "1");
				expect(overlaps(await within(time), await within(archive))).toBe(false);
			}
			// Not squeezed: the pill is as wide as its text asks, or as the card allows.
			const squeezed = await pill.evaluate((element) => element.scrollWidth > element.clientWidth);
			expect(squeezed).toBe(false);
		});
	}
}
