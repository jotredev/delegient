import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import {
	Dialog,
	DialogContent,
	DialogTitle,
	settingsDialogContentClass,
	settingsDialogFooterClass,
	settingsDialogHeaderClass,
} from "./dialog";
import { Sheet, SheetContent, SheetTitle } from "./sheet";

const noBoxChrome = (cls: string) => {
	const tokens = cls.split(/\s+/);
	expect(tokens.filter((t) => /(^|:)border(-|$)/.test(t))).toEqual([]);
	expect(tokens.filter((t) => /(^|:)shadow(-|$)/.test(t))).toEqual([]);
};

describe("Dialog", () => {
	it("is a borderless, shadowless flyout panel", () => {
		render(
			<Dialog open>
				<DialogContent>
					<DialogTitle>Title</DialogTitle>
				</DialogContent>
			</Dialog>,
		);
		const cls = screen.getByRole("dialog").className;
		noBoxChrome(cls);
		expect(cls).toContain("rounded-(--radius-panel)");
		expect(cls).toContain("bg-(--flyout)");
		expect(cls).toContain("p-5");
	});

	it("settings dialog surface, header and footer have no borders or shadow", () => {
		noBoxChrome(settingsDialogContentClass);
		expect(settingsDialogContentClass).toContain("rounded-(--radius-panel)");
		expect(settingsDialogContentClass).toContain("bg-(--flyout)");
		for (const cls of [settingsDialogHeaderClass, settingsDialogFooterClass]) {
			expect(cls).not.toMatch(/border-[bt]\b/);
			noBoxChrome(cls);
		}
	});
});

describe("Sheet", () => {
	it("right sheet floats 12px from the window edge with no border or shadow", () => {
		render(
			<Sheet open>
				<SheetContent>
					<SheetTitle>Title</SheetTitle>
				</SheetContent>
			</Sheet>,
		);
		const cls = screen.getByRole("dialog").className;
		noBoxChrome(cls);
		expect(cls).toContain("inset-y-3");
		expect(cls).toContain("right-3");
		expect(cls).toContain("rounded-(--radius-panel)");
		expect(cls).toContain("bg-(--flyout)");
	});
});
