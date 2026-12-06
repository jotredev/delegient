import { expect, test } from "@playwright/test";
import { installFakeAgent } from "./support/fake-bridge";

// NTF-003 RENDERER SMOKE (issue #2483, renderer slice). dev:web + fake bridge —
// not the canonical T0/P0 gate. The real transport boundary is exercised only in
// the packaged-app pod gate (#2697), which today runs a boot-level smoke (app
// launches, daemon ready), NOT this case — per-case pod coverage is future work.
// The notification bell (NotificationCenter) is
// platform-gated to Linux, so we override navigator.platform. The daemon's
// unread list is REST-routed; a needs-input notification then arrives over the
// fake notifications SSE stream (the session-driven part) and the unread badge
// count must track both — exactly the real transport's fetch + merge path.

// #2483 NTF-003.
test("renderer: notification center shows the correct unread count @T0 @NTF", async ({ page }) => {
	await installFakeAgent(page, { platform: "Linux x86_64" });

	// The daemon's initial unread list (two, one of them a needs-input alert).
	await page.route(/\/api\/v1\/notifications\?/, (route) =>
		route.fulfill({
			json: {
				notifications: [
					{
						id: "n1",
						type: "needs_input",
						title: "Worker needs your input",
						body: "",
						status: "unread",
						sessionId: "fake-a",
						projectId: "fake-proj",
						target: { kind: "session", sessionId: "fake-a" },
						createdAt: new Date().toISOString(),
					},
					{
						id: "n2",
						type: "ready_to_merge",
						title: "PR ready to merge",
						body: "",
						status: "unread",
						sessionId: "fake-b",
						projectId: "fake-proj",
						target: { kind: "session", sessionId: "fake-b" },
						createdAt: new Date().toISOString(),
					},
				],
			},
		}),
	);

	await page.goto("/#/projects/fake-proj");
	// The registered project's board renders the bell in its shared topbar.
	const bell = page.getByRole("button", { name: "2 unread notifications" });
	await expect(bell).toBeVisible();

	// A session-driven needs-input notification arrives over SSE (no refetch); the
	// count climbs to 3 through the transport's merge path.
	await page.evaluate(() =>
		window.__aoFakeAgent!.notify({
			id: "n3",
			type: "needs_input",
			title: "Second worker needs input",
			sessionId: "fake-c",
		}),
	);
	await expect(page.getByRole("button", { name: "3 unread notifications" })).toBeVisible();
});

test("renderer: long notification history keeps a bounded window and preserves reading position @T0 @NTF", async ({ page }) => {
	await installFakeAgent(page, { platform: "Linux x86_64" });
	const history = Array.from({ length: 250 }, (_, index) => ({
		id: `history-${index + 1}`,
		type: "session_completed",
		title: `History notification ${index + 1}`,
		body: index % 4 === 0 ? "Build finished.\nThe tests and typecheck passed.\nThe worker posted its summary." : "",
		status: "read",
		target: { kind: "session" },
		createdAt: new Date(Date.UTC(2025, 0, 1) - index * 60_000).toISOString(),
	}));
	const cursors = new Set<string>();
	const live = {
		...history[0]!,
		id: "live-notification",
		title: "New notification while reading",
		createdAt: new Date().toISOString(),
	};
	let livePublished = false;
	await page.route(/\/api\/v1\/notifications\?/, (route) => {
		const query = new URL(route.request().url()).searchParams;
		if (query.get("status") === "unread") return route.fulfill({ json: { notifications: [] } });
		const cursor = query.get("cursor") ?? "";
		cursors.add(cursor);
		const start = Number(cursor);
		const items = history.slice(start, start + 100);
		const nextCursor = start + items.length < history.length ? String(start + items.length) : undefined;
		return route.fulfill({ json: { notifications: start === 0 && livePublished ? [live, ...items] : items, nextCursor } });
	});
	await page.route(/\/api\/v1\/notifications\/read-all$/, (route) => route.fulfill({ json: { updatedCount: 1 } }));
	await page.route(/\/api\/v1\/notifications\/history-15$/, (route) => {
		if (route.request().method() !== "DELETE") return route.fallback();
		const [removed] = history.splice(history.findIndex((item) => item.id === "history-15"), 1);
		return route.fulfill({ json: { notification: removed } });
	});
	await page.route(/\/api\/v1\/notifications$/, (route) => {
		if (route.request().method() !== "DELETE") return route.fallback();
		history.length = 0;
		livePublished = false;
		return route.fulfill({ json: { clearEpoch: "notification-test", clearId: "clear-1", clearSequence: 1, deletedCount: 250 } });
	});

	await page.goto("/#/projects/fake-proj");
	await page.getByRole("button", { name: "Notifications", exact: true }).click();
	const panel = page.getByRole("dialog", { name: "Notifications" });
	const list = panel.getByRole("list");
	const cards = list.getByRole("listitem");
	await expect(list.getByText("History notification 1", { exact: true })).toBeVisible();
	expect(await cards.count()).toBeLessThan(25);
	const clearButton = (index: number) => list.getByRole("button", { name: `Clear notification: History notification ${index}`, exact: true });
	await clearButton(1).focus();
	for (let index = 2; index <= 16; index++) {
		await page.keyboard.press("Tab");
		await expect(clearButton(index)).toBeFocused();
	}
	await page.keyboard.press("Shift+Tab");
	await expect(clearButton(15)).toBeFocused();
	await page.keyboard.press("Enter");
	await expect(clearButton(15)).toHaveCount(0);
	await expect(clearButton(16)).toBeFocused();
	await panel.getByRole("button", { name: "Clear all" }).focus();

	// Measure both the history edge and its offset inside the viewport.
	const readingPosition = () => list.evaluate((viewport) => {
		const top = viewport.getBoundingClientRect().top;
		const cards = Array.from(viewport.querySelectorAll<HTMLElement>('[role="listitem"]'));
		const first = cards.find((card) => card.getBoundingClientRect().bottom > top);
		return {
			title: first?.querySelector("[aria-label]")?.getAttribute("aria-label"),
			offset: Math.round((first?.getBoundingClientRect().top ?? top) - top),
		};
	});
	await list.evaluate((viewport) => { viewport.scrollTop = viewport.scrollHeight; });
	await expect.poll(() => cursors.has("100")).toBe(true);
	await expect(list.getByText(/History notification 9[6-9]|History notification 100/).first()).toBeVisible();
	const olderPosition = await readingPosition();
	expect(olderPosition.title).toMatch(/^History notification 9\d$/);
	expect(await cards.count()).toBeLessThan(25);

	livePublished = true;
	await page.evaluate((item) => window.__aoFakeAgent!.notify(item), live);
	await expect(cards.first()).toHaveAttribute("aria-setsize", "201");
	await expect.poll(async () => (await readingPosition()).title).toBe(olderPosition.title);
	await expect.poll(async () => Math.abs((await readingPosition()).offset - olderPosition.offset)).toBeLessThanOrEqual(2);

	await list.evaluate((viewport) => { viewport.scrollTop = viewport.scrollHeight; });
	await expect.poll(() => cursors.has("200")).toBe(true);
	await expect(list.getByText(/History notification 19[6-9]|History notification 200/).first()).toBeVisible();
	expect(await cards.count()).toBeLessThan(25);
	await panel.getByRole("button", { name: "Clear all" }).click();
	await expect(cards).toHaveCount(0);
	await expect(panel.getByRole("button", { name: "Clear all" })).toBeDisabled();
});

test("renderer: keyboard pagination keeps focus and recovers a cursor interrupted by a live alert @T0 @NTF", async ({ page }) => {
	await installFakeAgent(page, { platform: "Linux x86_64" });
	const card = (id: string, title: string, minute: number) => ({
		id, title, type: "session_completed", body: "", status: "read",
		target: { kind: "session" },
		createdAt: new Date(Date.UTC(2025, 0, 1, 0, minute)).toISOString(),
	});
	const current = [card("current-2", "Current second", 2), card("current-1", "Current first", 1)];
	const older = card("older", "Earlier notification", 0);
	const live = { ...card("live", "Live notification", 3), createdAt: new Date().toISOString() };
	let livePublished = false;
	let cursorRequests = 0;
	let releasePage!: () => void;
	const pageReleased = new Promise<void>((resolve) => { releasePage = resolve; });

	await page.route(/\/api\/v1\/notifications\?/, async (route) => {
		const query = new URL(route.request().url()).searchParams;
		if (query.get("status") === "unread") return route.fulfill({ json: { notifications: [] } });
		if (query.has("cursor")) {
			cursorRequests += 1;
			await pageReleased;
			return route.fulfill({ json: { notifications: [older] } }).catch(() => {});
		}
		return route.fulfill({ json: { notifications: livePublished ? [live, ...current] : current, nextCursor: "earlier" } });
	});
	await page.route(/\/api\/v1\/notifications\/read-all$/, (route) => route.fulfill({ json: { updatedCount: 1 } }));

	try {
		await page.goto("/#/projects/fake-proj");
		await page.getByRole("button", { name: "Notifications", exact: true }).click();
		const list = page.getByRole("dialog", { name: "Notifications" }).getByRole("list");
		await list.getByRole("button", { name: "Clear notification: Current first" }).focus();
		await page.keyboard.press("Tab");
		const pager = list.getByRole("button", { name: "Load earlier notifications" });
		await expect(pager).toBeFocused();

		await page.keyboard.press("Enter");
		await expect.poll(() => cursorRequests).toBe(1);
		await expect(pager).toBeFocused();
		livePublished = true;
		await page.evaluate((item) => window.__aoFakeAgent!.notify(item), live);
		await expect.poll(() => cursorRequests).toBeGreaterThan(1);
		await expect(pager).toBeFocused();
		releasePage();

		await expect(list.getByText(older.title, { exact: true })).toBeVisible();
		await expect(pager).toBeFocused();
		await page.keyboard.press("Shift+Tab");
		await expect(list.getByRole("button", { name: `Clear notification: ${older.title}` })).toBeFocused();
	} finally {
		releasePage();
	}
});
