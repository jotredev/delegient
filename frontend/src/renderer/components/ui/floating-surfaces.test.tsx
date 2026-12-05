import { render } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { DropdownMenu, DropdownMenuCheckboxItem, DropdownMenuContent, DropdownMenuItem, DropdownMenuSwitchItem, DropdownMenuTrigger } from "./dropdown-menu";
import { Popover, PopoverContent, PopoverTrigger } from "./popover";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "./select";

function expectFlyout(el: Element | null) {
	expect(el).toBeTruthy();
	const cls = el!.className;
	expect(cls).toContain("bg-(--flyout)");
	expect(cls).toContain("rounded-(--radius-group)");
	expect(cls).not.toMatch(/(^|\s)border(\s|$)/);
	expect(cls).not.toMatch(/border-\(/);
	expect(cls).not.toMatch(/shadow-/);
}

describe("floating surfaces", () => {
	it("dropdown menu is a borderless flyout with symmetric rows", () => {
		render(
			<DropdownMenu defaultOpen>
				<DropdownMenuTrigger>open</DropdownMenuTrigger>
				<DropdownMenuContent>
					<DropdownMenuItem>One</DropdownMenuItem>
					<DropdownMenuCheckboxItem checked>Two</DropdownMenuCheckboxItem>
					<DropdownMenuSwitchItem checked>Three</DropdownMenuSwitchItem>
				</DropdownMenuContent>
			</DropdownMenu>,
		);
		expectFlyout(document.querySelector('[role="menu"]'));
		expect(document.querySelector('[role="menu"]')!.className).toContain("gap-0.5");
		const item = document.querySelector('[role="menuitem"]')!;
		expect(item.className).toContain("rounded-(--radius-row)");
		expect(item.className).toContain("h-9");
		expect(item.className).toContain("focus:bg-(--menu-row-hover)");
		const box = document.querySelector('[role="menuitemcheckbox"] span[aria-hidden]')!;
		expect(box.className).toContain("size-[18px]");
		expect(box.className).toContain("rounded-[6px]");
		expect(box.className).not.toContain("border");
		const sw = document.querySelector('[data-slot="switch"]')!;
		expect(sw.className).not.toContain("switch-inset");
		expect(sw.className).toContain("bg-foreground/15");
		expect(sw.className).not.toContain("border");
	});

	it("select is a borderless flyout and its trigger matches the secondary button", () => {
		render(
			<Select defaultOpen defaultValue="a">
				<SelectTrigger>
					<SelectValue />
				</SelectTrigger>
				<SelectContent>
					<SelectItem value="a">A</SelectItem>
				</SelectContent>
			</Select>,
		);
		expectFlyout(document.querySelector('[data-slot="select-content"]'));
		expect(document.querySelector('[data-slot="select-item"]')!.className).toContain("before:rounded-(--radius-row)");
		const trigger = document.querySelector('[data-slot="select-trigger"]')!;
		expect(trigger.className).toContain("bg-(--piece)");
		expect(trigger.className).toContain("rounded-(--radius-control)");
		expect(trigger.className).not.toMatch(/(^|\s)border(\s|$)/);
	});

	it("popover is a borderless flyout", () => {
		render(
			<Popover defaultOpen>
				<PopoverTrigger>t</PopoverTrigger>
				<PopoverContent>hi</PopoverContent>
			</Popover>,
		);
		expectFlyout(document.body.querySelector('[role="dialog"]'));
	});
});
