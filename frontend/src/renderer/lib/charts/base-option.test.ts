import { describe, expect, it } from "vitest";
import { baseOption, escapeHtml, readChartTheme, tooltipOption } from "./base-option";

const theme = { fontFamily: "Geist", grid: "g", muted: "m", text: "t", tooltipBackground: "tb", tooltipText: "tt" };

describe("chart base option", () => {
	it("reads every colour from a token", () => {
		const asked: string[] = [];
		const read = readChartTheme((value) => {
			asked.push(value);
			return `resolved(${value})`;
		});
		expect(asked).toEqual(expect.arrayContaining(["var(--color-foreground)", "var(--color-background)", "var(--color-border)", "var(--color-muted-foreground)"]));
		expect(read.tooltipBackground).toBe("resolved(var(--color-foreground))");
		expect(read.tooltipText).toBe("resolved(var(--color-background))");
	});

	it("never animates and carries the font", () => {
		expect(baseOption(theme)).toEqual({ animation: false, textStyle: { fontFamily: "Geist" } });
	});

	it("draws a flat inverted tooltip with a 6 px radius and no shadow", () => {
		const tooltip = tooltipOption(theme);
		expect(tooltip.backgroundColor).toBe("tb");
		expect(tooltip.textStyle.color).toBe("tt");
		expect(tooltip.extraCssText).toContain("box-shadow:none");
		expect(tooltip.extraCssText).toContain("border-radius:6px");
	});

	it("escapes text that goes into tooltip html", () => {
		expect(escapeHtml(`<b>"a" & b</b>`)).toBe("&lt;b&gt;&quot;a&quot; &amp; b&lt;/b&gt;");
	});
});
