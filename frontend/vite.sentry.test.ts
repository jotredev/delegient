import { describe, expect, it } from "vitest";
import { sentrySourceMaps } from "./vite.sentry";

describe("release source maps", () => {
	it("emits nothing for a build that is not published", () => {
		expect(sentrySourceMaps({})).toEqual({ sourcemap: false, plugins: [] });
	});

	it("emits nothing for a published build without a Sentry org, project and token", () => {
		expect(sentrySourceMaps({ DELEGIENT_PUBLISHED_BUILD: "1" })).toEqual({ sourcemap: false, plugins: [] });
		expect(sentrySourceMaps({ DELEGIENT_PUBLISHED_BUILD: "1", SENTRY_AUTH_TOKEN: "t" })).toEqual({ sourcemap: false, plugins: [] });
	});

	it("emits hidden maps with the Sentry debug ID plugin when org, project and token are set", () => {
		const config = sentrySourceMaps({ DELEGIENT_PUBLISHED_BUILD: "1", SENTRY_ORG: "o", SENTRY_PROJECT: "p", SENTRY_AUTH_TOKEN: "t" });
		expect(config.sourcemap).toBe("hidden");
		expect(config.plugins.length).toBeGreaterThan(0);
	});
});
