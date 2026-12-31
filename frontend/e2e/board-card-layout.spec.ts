import { expect, type Locator, type Page, test } from "@playwright/test";
import { installFakeAgent } from "./support/fake-bridge";

// jsdom has no layout, so the Board card's sizes and hit areas are measured here.

/** The card's width in the narrowest columns the Board lays out. */
const NARROW_CARD = 190;

/** Three reviewers holding this many unresolved comments between them. */
const reviewers = (comments: number) =>
	["octocat", "hubot", "monalisa"].map((reviewerId, index) => ({
		reviewerId,
		count: index === 0 ? comments - 2 : 1,
		links: [],
	}));

async function openCard(page: Page, status: string, { comments = 42, displayStatus = "" } = {}) {
	await installFakeAgent(page, {
		workers: [{ id: "card", unowned: true, title: "Review worker title", status, activity: "idle", issueId: "github:acme/web#98", displayStatus: displayStatus || undefined }],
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
						review: { decision: "changes_requested", hasUnresolvedHumanComments: true, unresolvedBy: reviewers(comments) },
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

/** The column of the review's finding: this much room inside the card. */
const TIGHT_CONTENT = 140;

for (const [name, width, comments] of [
	["a narrow card", NARROW_CARD, 42],
	// The card's 14px sides and 1px edges around 140px of room.
	["140px of room", TIGHT_CONTENT + 30, 12],
] as const) {
	test(`renderer: ${name} shows the PR number, avatars and comment count whole @BRD`, async ({ page }) => {
		const card = await openCard(page, "changes_requested", { comments });
		await card.evaluate((element, px) => {
			(element as HTMLElement).style.width = `${px}px`;
		}, width);
		await expect(card.locator("[data-board-card-chips]")).toHaveCSS("width", `${width - 30}px`);

		const chip = card.locator('[data-board-ref-chip^="pr-"]');
		const cut = await chip.evaluate((element) => {
			const bounds = element.getBoundingClientRect();
			const room = element.closest("[data-board-card-chips]")!.getBoundingClientRect();
			const problems: string[] = [];
			if (bounds.right > room.right + 0.5) problems.push("chip past the card");
			for (const node of element.querySelectorAll<HTMLElement>("*")) {
				if (node.closest(".sr-only") || node.closest('[aria-hidden="true"] > *')) continue;
				const box = node.getBoundingClientRect();
				const label = `${node.tagName} ${node.textContent?.trim()}`;
				if (box.right > bounds.right + 0.5 || box.left < bounds.left - 0.5 || box.bottom > bounds.bottom + 0.5) {
					problems.push(`${label} past the chip`);
				}
				if (getComputedStyle(node).overflow === "hidden" && node.scrollWidth > node.clientWidth) problems.push(`${label} truncated`);
			}
			return problems;
		});
		expect(cut).toEqual([]);
		expect(await deadPoints(chip)).toEqual([]);
		await expect(card.getByRole("link", { name: `${comments} comments on PR #12345` })).toHaveText(String(comments));
		await expect(card.getByRole("link", { name: /^PR #12345 / })).toContainText("PR #12345");
	});
}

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
				const [clock, button] = [await within(time), await within(archive)];
				expect(clock.x + clock.width).toBeLessThanOrEqual(button.x);
				expect(Math.abs(clock.y + clock.height / 2 - (button.y + button.height / 2))).toBeLessThanOrEqual(1);
			}
			// Not squeezed: the pill is as wide as its text asks, or as the card allows.
			const squeezed = await pill.evaluate((element) => element.scrollWidth > element.clientWidth);
			expect(squeezed).toBe(false);
		});
	}
}

for (const width of ["wide", "narrow"] as const) {
	test(`renderer: a long status keeps the pill's width and drops the time, ${width} @BRD`, async ({ page }) => {
		const card = await openCard(page, "changes_requested", { displayStatus: "Review failed" });
		if (width === "narrow") await narrow(card);
		const pill = card.locator("[data-board-pill] [data-workflow-status]");
		const time = card.locator("[data-board-card-top] [title]").last();
		await page.mouse.move(0, 0);

		const [label, row, clock] = [await within(pill), await within(card.locator("[data-board-card-top]")), await within(time)];
		const natural = await pill.evaluate((element) => {
			const free = element.cloneNode(true) as HTMLElement;
			Object.assign(free.style, { position: "absolute", width: "max-content", maxWidth: "none" });
			element.parentElement!.append(free);
			const measured = free.getBoundingClientRect().width;
			free.remove();
			return measured;
		});
		// The pill takes what its label asks, up to the whole row: the time never squeezes it.
		expect(Math.abs(label.width - Math.min(natural, row.width))).toBeLessThanOrEqual(1);
		expect(clock.y).toBeGreaterThanOrEqual(label.y + label.height);

		await card.hover({ position: { x: 20, y: 90 } });
		const archive = card.getByRole("button", { name: /^Archive / });
		await expect(archive).toHaveCSS("opacity", "1");
		expect(await within(pill)).toEqual(label);
		expect(overlaps(await within(pill), await within(archive))).toBe(false);
	});
}
