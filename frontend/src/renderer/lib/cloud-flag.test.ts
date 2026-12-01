import { afterEach, describe, expect, it, vi } from "vitest";
import { cloudBuildEnabled } from "./cloud-flag";

describe("cloudBuildEnabled", () => {
	afterEach(() => vi.unstubAllEnvs());

	it("fails closed when the build flag is missing", () => {
		vi.stubEnv("VITE_DELEGIENT_CLOUD", undefined);
		expect(cloudBuildEnabled()).toBe(false);
	});

	it("opens only for the explicit on value", () => {
		vi.stubEnv("VITE_DELEGIENT_CLOUD", "on");
		expect(cloudBuildEnabled()).toBe(true);
		vi.stubEnv("VITE_DELEGIENT_CLOUD", "true");
		expect(cloudBuildEnabled()).toBe(false);
	});
});
