import { fireEvent, render, screen } from "@testing-library/react";
import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { Segmented } from "./segmented";

let reduced = false;

vi.mock("motion/react", async (orig) => {
	const actual = await orig<typeof import("motion/react")>();
	return {
		...actual,
		useReducedMotion: () => reduced,
		motion: {
			...actual.motion,
			span: ({ transition, layoutId, children, className }: { transition?: unknown; layoutId?: string; children?: ReactNode; className?: string }) => (
				<span data-testid="indicator" data-layout-id={layoutId} data-transition={JSON.stringify(transition)} className={className}>
					{children}
				</span>
			),
		},
	};
});

const options = [
	{ value: "a", label: "Alpha" },
	{ value: "b", label: "Beta" },
	{ value: "c", label: "Gamma", disabled: true },
] as const;

describe("Segmented", () => {
	beforeEach(() => {
		reduced = false;
	});

	it("renders options as radios and reports clicks", () => {
		const onValueChange = vi.fn();
		render(<Segmented value="a" onValueChange={onValueChange} options={options} aria-label="pick" />);
		expect(screen.getAllByRole("radio")).toHaveLength(3);
		fireEvent.click(screen.getByRole("radio", { name: "Beta" }));
		expect(onValueChange).toHaveBeenCalledWith("b");
	});

	it("marks the active option and puts the indicator inside it", () => {
		render(<Segmented value="b" onValueChange={() => {}} options={options} aria-label="pick" />);
		const active = screen.getByRole("radio", { name: "Beta" });
		expect(active).toHaveAttribute("aria-checked", "true");
		expect(active.querySelector("[data-testid=indicator]")).not.toBeNull();
		expect(screen.getByRole("radio", { name: "Alpha" }).querySelector("[data-testid=indicator]")).toBeNull();
		expect(screen.getAllByTestId("indicator")).toHaveLength(1);
	});

	it("does not call back for a disabled option", () => {
		const onValueChange = vi.fn();
		render(<Segmented value="a" onValueChange={onValueChange} options={options} aria-label="pick" />);
		fireEvent.click(screen.getByRole("radio", { name: "Gamma" }));
		expect(onValueChange).not.toHaveBeenCalled();
	});

	it("animates the indicator with a spring by default", () => {
		render(<Segmented value="a" onValueChange={() => {}} options={options} aria-label="pick" />);
		const t = JSON.parse(screen.getByTestId("indicator").dataset.transition ?? "{}");
		expect(t).toMatchObject({ type: "spring", duration: 0.45, bounce: 0.15 });
	});

	it("skips the animation under reduced motion", () => {
		reduced = true;
		render(<Segmented value="a" onValueChange={() => {}} options={options} aria-label="pick" />);
		const t = JSON.parse(screen.getByTestId("indicator").dataset.transition ?? "{}");
		expect(t.duration).toBe(0);
	});

	it("gives each instance its own layoutId", () => {
		render(
			<>
				<Segmented value="a" onValueChange={() => {}} options={options} aria-label="one" />
				<Segmented value="a" onValueChange={() => {}} options={options} aria-label="two" />
			</>,
		);
		const [one, two] = screen.getAllByTestId("indicator");
		expect(one.dataset.layoutId).not.toBe(two.dataset.layoutId);
	});

	it("truncates long labels", () => {
		render(<Segmented value="a" onValueChange={() => {}} options={[{ value: "a", label: "Una etiqueta extremadamente larga en español" }]} aria-label="pick" />);
		expect(screen.getByText("Una etiqueta extremadamente larga en español")).toHaveClass("truncate");
	});
});
