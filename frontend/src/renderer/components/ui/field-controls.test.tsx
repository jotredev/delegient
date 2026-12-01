import { render } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Checkbox } from "./checkbox";
import { Input } from "./input";
import { Switch } from "./switch";

const hasBox = (el: Element) =>
	el.className.split(/\s+/).some((c) => c === "border" || c.startsWith("border-border") || c.startsWith("shadow-"));

describe("borderless field controls", () => {
	it("Input has no box border or shadow, h-9 and a 2px focus ring", () => {
		const { container } = render(<Input />);
		const el = container.querySelector("input") as HTMLElement;
		expect(hasBox(el)).toBe(false);
		expect(el.className).toContain("h-9");
		expect(el.className).toContain("focus-visible:ring-2");
		expect(el.className).toContain("bg-(--piece)");
	});

	it("Checkbox has no box border or shadow, 18px and radius 6", () => {
		const { container } = render(<Checkbox />);
		const el = container.querySelector("button") as HTMLElement;
		expect(hasBox(el)).toBe(false);
		expect(el.className).toContain("size-[18px]");
		expect(el.className).toContain("rounded-[6px]");
	});

	it("Switch has no box border or shadow", () => {
		const { container } = render(<Switch />);
		const el = container.querySelector("button") as HTMLElement;
		expect(hasBox(el)).toBe(false);
	});

	it("all three keep disabled:opacity-50", () => {
		const { container } = render(
			<>
				<Input disabled />
				<Checkbox disabled />
				<Switch disabled />
			</>,
		);
		for (const sel of ["input", "button[role=checkbox]", "button[role=switch]"]) {
			expect((container.querySelector(sel) as HTMLElement).className).toContain("disabled:opacity-50");
		}
	});
});
