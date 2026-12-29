import type { Page } from "@playwright/test";

/** Opens a project's Board from its sidebar menu; clicking the project name only expands it. */
export async function openBoardFromSidebar(page: Page, projectName: string): Promise<void> {
	await page.getByRole("button", { name: `Project actions for ${projectName}`, exact: true }).click({ force: true });
	await page.getByRole("menuitem", { name: "Open the Board" }).click();
}
