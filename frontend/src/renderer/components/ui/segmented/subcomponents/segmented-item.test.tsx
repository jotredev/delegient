import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { TooltipProvider } from "../../tooltip";
import { Segmented } from "../segmented";
import { SegmentedItem } from "./segmented-item";

/** Renders a three-option selector to static markup. */
function render(display?: "reveal" | "full") {
	return renderToStaticMarkup(
		<TooltipProvider>
			<Segmented aria-label="Theme" defaultValue="dark" display={display}>
				<SegmentedItem value="light">Light</SegmentedItem>
				<SegmentedItem value="dark">Dark</SegmentedItem>
				<SegmentedItem value="system">System</SegmentedItem>
			</Segmented>
		</TooltipProvider>,
	);
}

/** Returns the opening tags of every option. */
function items(html: string) {
	return html.match(/<button[^>]*>/g) ?? [];
}

describe("SegmentedItem", () => {
	it("marks only the chosen option as selected", () => {
		const selected = items(render()).filter((tag) => tag.includes("data-segmented-selected"));
		expect(selected).toHaveLength(1);
		expect(selected[0]).toContain("data-segmented-item");
		expect(render()).toMatch(/data-segmented-selected=""[^>]*>.*?Dark<\/span>/);
	});

	it("keeps the radio semantics next to the tooltip trigger", () => {
		const [light, dark] = items(render());
		expect(dark).toContain('role="radio"');
		expect(dark).toContain('aria-checked="true"');
		expect(light).toContain('aria-checked="false"');
	});

	it("hides the names of the unchosen options visually with reveal", () => {
		const html = render("reveal");
		expect(html).toMatch(/class="[^"]*sr-only[^"]*"[^>]*>Light</);
		expect(html).not.toMatch(/class="[^"]*sr-only[^"]*"[^>]*>Dark</);
	});

	it("shows every name with full", () => {
		expect(render("full")).not.toContain("sr-only");
	});
});
