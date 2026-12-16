import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Loader2, SpinningIcon } from "./app-icons";

describe("SpinningIcon", () => {
	it("spins a wrapping span and leaves the SVG still", () => {
		render(<SpinningIcon aria-hidden="true" className="size-3 animate-spin text-muted-foreground" data-testid="spin" icon={Loader2} />);
		const host = screen.getByTestId("spin");
		expect(host.tagName).toBe("SPAN");
		expect(host).toHaveClass("block", "size-3", "animate-spin", "text-muted-foreground");
		const svg = host.querySelector("svg")!;
		expect(svg).toHaveClass("size-full");
		expect(svg).not.toHaveClass("animate-spin");
		expect(svg).toHaveAttribute("aria-hidden", "true");
	});

	it("names itself as an image when it carries a label", () => {
		render(<SpinningIcon aria-label="running" className="size-3 animate-spin" icon={Loader2} />);
		expect(screen.getByRole("img", { name: "running" })).toHaveAttribute("data-spinning-icon");
	});
});
