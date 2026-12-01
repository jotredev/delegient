import { describe, expect, test } from "vitest";
import * as config from "./constants";

describe("components/segmented", () => {
	test("measures and motion match the mockups", () => {
		expect(config.SEGMENTED_COLLAPSED_WIDTH).toBe(40);
		expect(config.SEGMENTED_PADDING).toBe(4);
		expect(config.SEGMENTED_MOTION).toEqual({
			indicator: { duration: 0.45, ease: [0.215, 0.61, 0.355, 1] },
			fade: { duration: 0.2, ease: [0.25, 0.46, 0.45, 0.94] },
			label: { duration: 0.35, delay: 0.08, ease: [0.25, 0.46, 0.45, 0.94] },
			icon: { duration: 0.5, ease: [0.34, 1.56, 0.64, 1], from: { rotate: -60, scale: 0.7 } },
		});
	});
});
