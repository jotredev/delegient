import { describe, expect, it } from "vitest";
import { DEFAULT_POSTHOG_PROJECT_KEY } from "./posthog-config";

describe("PostHog defaults", () => {
	it("ships no project key, so nothing is sent without configuration", () => {
		expect(DEFAULT_POSTHOG_PROJECT_KEY).toBe("");
	});
});
