// @vitest-environment jsdom
import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Button } from "./button";

const VARIANTS = ["primary", "accent", "secondary", "outline", "ghost", "quiet", "destructive", "destructive-ghost", "link"] as const;

describe("Button", () => {
	it.each(VARIANTS)("%s is borderless and flat", (variant) => {
		render(<Button variant={variant}>Go</Button>);
		const button = screen.getByRole("button");
		expect(button).not.toHaveClass("border");
		expect(button.className).not.toMatch(/(^|\s)(border-|shadow)/);
	});

	it("has the control radius, press scale and focus ring on the base", () => {
		render(<Button>Go</Button>);
		expect(screen.getByRole("button")).toHaveClass(
			"rounded-(--radius-control)",
			"active:scale-[0.98]",
			"motion-reduce:active:scale-100",
			"focus-visible:ring-2",
		);
	});

	it.each([
		["xs", "h-7"],
		["sm", "h-8"],
		["default", "h-9"],
		["lg", "h-10"],
		["icon-xs", "size-7"],
		["icon-sm", "size-8"],
		["icon", "size-9"],
	] as const)("size %s maps to %s", (size, cls) => {
		render(<Button size={size}>Go</Button>);
		expect(screen.getByRole("button")).toHaveClass(cls);
	});

	it("secondary and outline are a piece fill", () => {
		render(
			<>
				<Button variant="secondary">A</Button>
				<Button variant="outline">B</Button>
			</>,
		);
		for (const b of screen.getAllByRole("button")) {
			expect(b).toHaveClass("bg-(--piece)");
		}
	});

	it("ghost and quiet use the row hover and active pills", () => {
		render(
			<>
				<Button variant="ghost">A</Button>
				<Button variant="quiet">B</Button>
			</>,
		);
		for (const b of screen.getAllByRole("button")) {
			expect(b).toHaveClass("hover:bg-(--list-row-hover)", "aria-pressed:bg-(--list-row-active)", "aria-expanded:bg-(--list-row-active)");
		}
	});
});
