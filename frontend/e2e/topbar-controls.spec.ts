import { expect, test } from "@playwright/test";
import { installFakeAgent } from "./support/fake-bridge";

for (const mode of ["light", "dark"]) {
	test(`@P0 topbar controls preserve affordances in ${mode} mode`, async ({ page }) => {
		await page.setViewportSize({ width: 1800, height: 900 });
		await installFakeAgent(page, { projectId: "ao-demo", workers: [{ id: "demo-working", title: "Topbar review", status: "working" }] });
		await page.addInitScript((theme) => {
			Object.defineProperty(navigator, "platform", { get: () => "MacIntel", configurable: true });
			Object.defineProperty(navigator, "userAgentData", { get: () => ({ platform: "macOS" }), configurable: true });
			localStorage.setItem("ao.theme", theme);
		}, mode);
		await page.route("**/api/v1/projects/ao-demo/cues", (route) => route.fulfill({ json: { cues: [] } }));
		await page.goto("/#/projects/ao-demo/sessions/demo-working");
		await expect(page.locator(".workspace-topbar-actions").first()).toBeVisible({ timeout: 20_000 });
		await page.evaluate((theme) => { document.documentElement.dataset.theme = theme; }, mode);
		const actions = page.locator(".center-panel-shell--floating-topbar .workspace-topbar-actions");
		const button = actions.locator("button.group\\/button:not(:disabled)").first();
		await expect(button).toBeVisible();
		if (mode === "light") {
			const foreground = await button.evaluate((element) => {
				const reference = document.createElement("span");
				reference.style.color = "var(--color-foreground)";
				element.append(reference);
				const color = getComputedStyle(reference).color;
				reference.remove();
				return color;
			});
			await expect(button).toHaveCSS("color", foreground);
		}
		await expect(button).toHaveCSS("transition-property", /gap/);
		await expect(button).toHaveCSS("transition-property", /padding-inline/);
		// Ghost-family buttons hover with the --list-row-hover pill painted on the
		// button itself (DESIGN.md, Buttons).
		const fill = (locator: typeof button) => locator.evaluate((element) => getComputedStyle(element).backgroundColor);
		// Any color with zero alpha, whatever notation the browser serializes it in.
		const isClear = async (locator: typeof button) => /^rgba\(0, 0, 0, 0\)$|\/ 0\)$/.test(await fill(locator));
		const run = actions.getByRole("button", { name: "Run a cue", exact: true });
		await run.hover();
		await expect(page.getByRole("menu")).toBeVisible();
		const expectedHover = await run.evaluate((element) => {
			const reference = document.createElement("span");
			reference.style.backgroundColor = "var(--list-row-hover)";
			element.append(reference);
			const color = getComputedStyle(reference).backgroundColor;
			reference.remove();
			return color;
		});
		await expect.poll(() => fill(run)).toBe(expectedHover);
		await page.getByRole("menu").hover();
		await expect.poll(() => isClear(run)).toBe(true);
		await page.keyboard.press("Escape");
		const editor = actions.getByRole("button", { name: "Open in Cursor", exact: true });
		const editorGroup = editor.locator("../..");
		await editor.click();
		await page.mouse.move(0, 0);
		await expect.poll(() => isClear(editor)).toBe(true);
		await expect.poll(() => isClear(editorGroup)).toBe(true);
		await page.keyboard.press("Tab");
		const options = actions.getByRole("button", { name: "Open workspace options" });
		await expect(options).toBeFocused();
		await expect.poll(() => isClear(options)).toBe(false);
		await button.evaluate((element) => {
			const clone = element.cloneNode(true) as HTMLButtonElement;
			clone.disabled = true;
			clone.dataset.testid = "disabled-topbar-fixture";
			element.parentElement!.append(clone);
		});
		const disabled = page.getByTestId("disabled-topbar-fixture");
		await expect(disabled).toHaveCSS("cursor", "not-allowed");
		await expect(disabled).toHaveCSS("pointer-events", "auto");
		await expect(disabled).toHaveCSS("opacity", "0.35");
		await disabled.hover();
		// Check after the 120 ms background transition: read at its start, the fill is still
		// clear even when the hover would paint it.
		await page.waitForTimeout(300);
		await expect.poll(() => isClear(disabled)).toBe(true);
	});
}

// Desktop ships one color style: a style saved by an older build is ignored and
// the filled action keeps the Delegient text color.
for (const mode of ["light", "dark"]) {
	for (const palette of ["vercel", "gruvbox", "orchestrate"]) {
		test(`@P0 filled topbar actions keep their text color with a stored ${palette} style in ${mode} mode`, async ({ page }) => {
			await page.setViewportSize({ width: 1800, height: 900 });
			await installFakeAgent(page, { projectId: "topbar-palette" });
			await page.addInitScript(({ mode, palette }) => {
				Object.defineProperty(navigator, "platform", { get: () => "MacIntel", configurable: true });
				Object.defineProperty(navigator, "userAgentData", { get: () => ({ platform: "macOS" }), configurable: true });
				localStorage.setItem("ao.theme", mode);
				localStorage.setItem("ao.theme-style", palette);
			}, { mode, palette });
			await page.goto("/#/projects/topbar-palette/sessions/topbar-palette-orchestrator");
			const action = page.locator(".center-panel-shell--floating-topbar .workspace-topbar-actions").getByRole("button", { name: "New task", exact: true });
			await expect(action).toBeEnabled({ timeout: 20_000 });
			await expect(page.locator("html")).toHaveAttribute("data-theme", mode);
			await expect(page.locator("html")).not.toHaveAttribute("data-style-theme", /.*/);
			const expected = await action.evaluate((element) => {
				const reference = document.createElement("span");
				reference.style.color = "var(--foreground)";
				element.append(reference);
				const color = getComputedStyle(reference).color;
				reference.remove();
				return color;
			});
			await expect(action).toHaveCSS("color", expected);
			await action.hover();
			await expect(action).toHaveCSS("color", expected);
			await page.mouse.down();
			try {
				await expect(action).toHaveCSS("color", expected);
			} finally {
				await page.mouse.move(0, 0);
				await page.mouse.up();
			}
		});
	}
}
