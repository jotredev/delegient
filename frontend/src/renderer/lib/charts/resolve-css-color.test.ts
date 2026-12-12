import { afterEach, describe, expect, it, vi } from "vitest";
import { resolveCssColor } from "./resolve-css-color";

afterEach(() => vi.restoreAllMocks());

describe("resolveCssColor", () => {
	it("returns an rgb colour untouched", () => {
		expect(resolveCssColor("rgb(10, 20, 30)")).toBe("rgb(10, 20, 30)");
	});

	it("returns the input when nothing can resolve it", () => {
		vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue({} as unknown as CanvasRenderingContext2D);
		expect(resolveCssColor("var(--missing)")).toBe("var(--missing)");
	});

	it("rasterizes colours that are not rgb through a 1x1 canvas", () => {
		const fillStyle = vi.fn();
		const context = {
			fillRect: vi.fn(),
			getImageData: () => ({ data: [255, 128, 0, 255] }),
			set fillStyle(value: string) {
				fillStyle(value);
			},
		};
		vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue(context as unknown as CanvasRenderingContext2D);
		expect(resolveCssColor("color(srgb 1 0.5 0)")).toBe("rgb(255, 128, 0)");
		expect(fillStyle).toHaveBeenCalledWith("color(srgb 1 0.5 0)");
	});

	it("keeps the alpha channel as a fraction", () => {
		const context = { fillRect: vi.fn(), fillStyle: "", getImageData: () => ({ data: [0, 0, 0, 51] }) };
		vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue(context as unknown as CanvasRenderingContext2D);
		expect(resolveCssColor("color(srgb 0 0 0 / 0.2)")).toBe("rgba(0, 0, 0, 0.2)");
	});

	it("falls back to the input when there is no canvas", () => {
		vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue(null);
		expect(resolveCssColor("color(srgb 1 0 0)")).toBe("color(srgb 1 0 0)");
	});
});
