import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { FileOpenMenu } from "./FileOpenMenu";

function renderMenu(onOpenBeside?: () => void) {
	const onOpenTab = vi.fn();
	render(
		<FileOpenMenu path="src/app.js" onOpenTab={onOpenTab} onOpenBeside={onOpenBeside}>
			<button type="button">app.js</button>
		</FileOpenMenu>,
	);
	return onOpenTab;
}

describe("FileOpenMenu", () => {
	it("asks where to open the file, naming it and its path", async () => {
		const onOpenBeside = vi.fn();
		const onOpenTab = renderMenu(onOpenBeside);
		await userEvent.click(screen.getByRole("button", { name: "app.js" }));
		const menu = await screen.findByTestId("file-open-menu");
		expect(menu).toHaveTextContent("app.js");
		expect(menu).toHaveTextContent("src/app.js");
		await userEvent.click(screen.getByRole("menuitem", { name: "Open beside chat" }));
		expect(onOpenBeside).toHaveBeenCalledTimes(1);
		expect(onOpenTab).not.toHaveBeenCalled();
	});

	it("opens in a new tab from its first row", async () => {
		const onOpenTab = renderMenu(vi.fn());
		await userEvent.click(screen.getByRole("button", { name: "app.js" }));
		await userEvent.click(await screen.findByRole("menuitem", { name: "Open in new tab" }));
		expect(onOpenTab).toHaveBeenCalledTimes(1);
	});

	it("leaves out Open beside where the chat cannot split", async () => {
		renderMenu(undefined);
		await userEvent.click(screen.getByRole("button", { name: "app.js" }));
		await screen.findByRole("menuitem", { name: "Open in new tab" });
		expect(screen.queryByRole("menuitem", { name: "Open beside chat" })).toBeNull();
	});

	it("keeps the path's own actions below", async () => {
		renderMenu(vi.fn());
		await userEvent.click(screen.getByRole("button", { name: "app.js" }));
		expect(await screen.findByRole("menuitem", { name: "Copy path" })).toBeInTheDocument();
	});
});
