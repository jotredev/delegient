import { expect, test, type Locator, type Page } from "@playwright/test";
import { installFakeAgent } from "./support/fake-bridge";
import {
	ideaDocument,
	installFakePlanning,
	PLANNING_CHAT,
	PLANNING_ORCHESTRATOR,
	PLANNING_PROJECT,
	PLANNING_REPO,
} from "./support/fake-planning";

// The whole Planning journey in the renderer, from an idea to an orchestrator
// and its removal. The daemon and the issue tracker are faked, so what the
// daemon does on delete (worktrees, caches, branches) is not proven here: that
// part needs the Go tests and the real app.

/** The titles on the idea wall, in the order they read. */
const wallTitles = (page: Page) => page.locator("[data-idea-id] article h3").allTextContents();

async function openPlanning(page: Page) {
	await page.getByRole("button", { name: `Project actions for ${PLANNING_PROJECT}`, exact: true }).click({ force: true });
	await page.getByRole("menuitem", { name: "Planning" }).click();
}

test("from an idea to an orchestrator and back @T0", async ({ page }) => {
	await installFakeAgent(page, { expandProject: true });
	const planning = await installFakePlanning(page);
	const written = (suffix: string) => planning.writes.filter((write) => write.request.endsWith(suffix));
	const card = (title: string) => page.getByRole("article", { name: title });
	const chats = page.getByRole("navigation", { name: "Planning chats" });

	await test.step("enter from the project menu", async () => {
		await page.goto("/#/");
		await openPlanning(page);
		await expect(page.getByText("No ideas yet")).toBeVisible();
	});

	await test.step("open a chat and see three ideas come out of it", async () => {
		await chats.getByRole("button", { name: "New chat" }).click();
		const composer = page.locator("[data-chat-composer-box] [contenteditable=true]");
		await composer.fill("I want three improvements.");
		await composer.press("Enter");
		await expect(page).toHaveURL(new RegExp(`planning/chats/${PLANNING_CHAT}`));
		await expect(page.getByText("I saved three ideas.")).toBeVisible({ timeout: 15_000 });
		// The plans are listed under their chat; no panel repeats them on the right.
		await expect(chats.getByRole("button", { name: /^Options for (Dark mode|Export to CSV|Faster search)$/ })).toHaveCount(3);
		await expect(page.getByRole("complementary", { name: "Ideas" })).toHaveCount(0);
		// The chat belongs to Planning alone, not to the project's sidebar rows.
		await expect(page.getByRole("button", { name: "Open Project orchestrator" })).toBeVisible();
		await expect(page.getByRole("button", { name: "Open Plan the release" })).toHaveCount(0);
	});

	await test.step("the row options take the clicks, and the arrow unfolds", async () => {
		// Real pointer clicks: which element gets them is what component tests cannot see.
		const toggle = chats.getByRole("button", { name: /^Plans of / });
		const clickMiddle = async (target: Locator) => {
			const box = (await target.boundingBox())!;
			await page.mouse.click(box.x + box.width / 2, box.y + box.height / 2);
		};
		const menu = page.getByRole("menu");
		await expect(toggle).toHaveAttribute("aria-expanded", "true");
		const chatOptions = chats.getByRole("button", { name: /^Options for / }).first();
		// With the pointer away, the count's place belongs to the arrow's button.
		await page.mouse.move(0, 0);
		const place = (await chatOptions.boundingBox())!;
		const owner = await page.evaluate(
			([x, y]) => document.elementFromPoint(x, y)?.closest("button")?.getAttribute("aria-label"),
			[place.x + place.width / 2, place.y + place.height / 2] as const,
		);
		expect(owner).toMatch(/^Plans of /);

		await clickMiddle(chatOptions);
		await expect(menu.getByRole("menuitem", { name: "Delete chat" })).toBeVisible();
		await expect(toggle).toHaveAttribute("aria-expanded", "true");
		await page.keyboard.press("Escape");
		await expect(menu).toHaveCount(0);

		const url = page.url();
		await clickMiddle(chats.getByRole("button", { name: "Options for Dark mode" }));
		await expect(menu.getByRole("menuitem", { name: "Download" })).toBeVisible();
		expect(page.url()).toBe(url);
		await page.keyboard.press("Escape");
		await expect(menu).toHaveCount(0);

		// The arrow is the right end of the disclosure.
		const clickArrow = async () => {
			const box = (await toggle.boundingBox())!;
			await page.mouse.click(box.x + box.width - 10, box.y + box.height / 2);
		};
		await clickArrow();
		await expect(toggle).toHaveAttribute("aria-expanded", "false");
		await expect(menu).toHaveCount(0);
		await clickArrow();
		await expect(toggle).toHaveAttribute("aria-expanded", "true");
	});

	await test.step("answer a pending question from its card", async () => {
		await chats.getByRole("button", { name: /All plans/ }).click();
		const pending = card("Export to CSV");
		await expect(pending.getByText("Needs you")).toBeVisible();
		await pending.getByRole("button", { name: "Every row" }).click();
		await expect(pending.getByText("Ready")).toBeVisible();
		await expect(pending.getByText("Which rows should the export include?")).toHaveCount(0);
		expect(written("/questions/q-scope/answer").map((write) => write.body)).toEqual([{ answer: "Every row" }]);
	});

	await test.step("reorder the ideas by dragging", async () => {
		await expect.poll(() => wallTitles(page)).toEqual(["Dark mode", "Export to CSV", "Faster search"]);
		const from = (await card("Faster search").locator("h3").boundingBox())!;
		const to = (await card("Dark mode").locator("h3").boundingBox())!;
		await page.mouse.move(from.x + 4, from.y + from.height / 2);
		await page.mouse.down();
		await page.mouse.move(to.x + 4, to.y + to.height / 2, { steps: 20 });
		await page.mouse.up();
		await expect.poll(() => planning.ideas.map((idea) => idea.title)).toEqual(["Faster search", "Dark mode", "Export to CSV"]);
		// The daemon's order is what a fresh read draws.
		await page.reload();
		await expect.poll(() => wallTitles(page)).toEqual(["Faster search", "Dark mode", "Export to CSV"]);
	});

	await test.step("read an idea's document and download it", async () => {
		await page.getByRole("button", { name: "Open the document of Dark mode" }).click();
		await expect(page.getByRole("heading", { name: "Dark mode", level: 1 })).toBeVisible();
		await expect(page.getByText("A dark theme for the whole app.")).toBeVisible();
		await page.getByRole("button", { name: "Download or open" }).click();
		await page.getByRole("menuitem", { name: "Download" }).click();
		const dark = planning.ideas.find((idea) => idea.title === "Dark mode")!;
		await expect
			.poll(() => page.evaluate(() => (window as unknown as { __planningDocuments: unknown[] }).__planningDocuments))
			.toEqual([{ action: "save", ideaId: dark.id, title: dark.title, content: ideaDocument(dark) }]);
		// A click made while the menu is still closing does not navigate.
		await expect(page.getByRole("button", { name: "Download or open" })).toBeFocused();
	});

	await test.step("create an issue at the simulated tracker", async () => {
		await chats.getByRole("button", { name: /All plans/ }).click();
		await card("Faster search").getByRole("button", { name: "Create issue" }).click();
		const dialog = page.getByRole("dialog");
		await expect(dialog).toContainText(PLANNING_REPO);
		await expect(dialog).toContainText("Faster search");
		await dialog.getByRole("button", { name: "Create", exact: true }).click();
		await expect(dialog).toHaveCount(0);
		await expect(card("Faster search")).toContainText("#41");
		await expect(card("Faster search").getByRole("button", { name: "Create issue" })).toHaveCount(0);
		expect(written("/planning/issues").map((write) => write.body).filter((body) => JSON.stringify(body).includes("idea-search"))).toEqual([
			{ ideaIds: ["idea-search"], preview: true },
			{ ideaIds: ["idea-search"], preview: false, fingerprints: { "idea-search": "fp-idea-search" } },
		]);
	});

	await test.step("launch one plan with an orchestrator from its row", async () => {
		await chats.getByRole("button", { name: /^Plan the release/ }).click();
		// A row's options show, and take clicks, on hover.
		await chats.getByRole("button", { name: /^Dark mode/ }).hover();
		await chats.getByRole("button", { name: "Options for Dark mode" }).click();
		await page.getByRole("menuitem", { name: "Launch with orchestrator" }).click();
		const dialog = page.getByRole("dialog", { name: "Create the issue and launch?" });
		await expect(dialog).toContainText(PLANNING_REPO);
		await dialog.getByRole("button", { name: "Create and launch" }).click();
		await expect(page).toHaveURL(new RegExp(`sessions/${PLANNING_ORCHESTRATOR}`));
		expect(written("/planning/launch").map((write) => write.body)).toMatchObject([
			{ ideaIds: ["idea-dark"], target: "orchestrator" },
		]);
	});

	await test.step("delete the orchestrator and keep the ideas", async () => {
		const orchestrator = page.getByRole("button", { name: "Open Dark mode", exact: true });
		await page.getByRole("button", { name: "Toggle Dark mode workers" }).click();
		await expect(page.getByRole("button", { name: "Open Worker 1" })).toBeVisible();
		await orchestrator.click({ button: "right" });
		await page.getByRole("menuitem", { name: "Delete orchestrator" }).click();
		const dialog = page.getByRole("dialog", { name: "Work will be lost" });
		await expect(dialog).toContainText("Worker 1: working now");
		await expect(dialog).toContainText("Worker 2: branch session/fake-proj-worker-b is not integrated into main");
		// Nothing is removed until the warning is accepted.
		expect(written("/deletion")).toHaveLength(0);
		await dialog.getByRole("button", { name: "Delete anyway" }).click();
		await expect(dialog).toHaveCount(0);
		expect(written("/deletion").map((write) => write.body)).toMatchObject([
			{ acknowledged: ["working:a", "unmerged:b"] },
		]);
		await expect(orchestrator).toHaveCount(0);
		await expect(page.getByRole("button", { name: "Open Worker 1" })).toHaveCount(0);

		await openPlanning(page);
		await expect.poll(() => wallTitles(page)).toEqual(["Faster search", "Dark mode", "Export to CSV"]);
		await expect(card("Dark mode").getByText("Ready")).toBeVisible();
	});
});
