import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger, MenuModalDefaultContext } from "./dropdown-menu";

function Menu() {
	return (
		<DropdownMenu defaultOpen>
			<DropdownMenuTrigger>Open</DropdownMenuTrigger>
			<DropdownMenuContent>
				<DropdownMenuItem>One</DropdownMenuItem>
			</DropdownMenuContent>
		</DropdownMenu>
	);
}

describe("DropdownMenu modality", () => {
	it("stays non-modal by default, so the page behind keeps its pointer", () => {
		render(<Menu />);
		expect(screen.getByRole("menu")).toBeTruthy();
		expect(document.body.style.pointerEvents).not.toBe("none");
	});

	it("is modal inside a dialog, so its own scroll lock lets the wheel scroll it", () => {
		render(
			<MenuModalDefaultContext.Provider value>
				<Menu />
			</MenuModalDefaultContext.Provider>,
		);
		expect(screen.getByRole("menu")).toBeTruthy();
		expect(document.body.style.pointerEvents).toBe("none");
	});
});
