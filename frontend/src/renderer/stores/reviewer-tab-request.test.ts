import { beforeEach, describe, expect, it } from "vitest";
import { requestReviewerTab, takeReviewerTabRequest, useReviewerTabRequestStore } from "./reviewer-tab-request";

describe("reviewer tab request", () => {
	beforeEach(() => useReviewerTabRequestStore.setState({ sessionId: null }));

	it("is taken once", () => {
		requestReviewerTab("sess-1");
		expect(takeReviewerTabRequest("sess-1")).toBe(true);
		expect(takeReviewerTabRequest("sess-1")).toBe(false);
	});

	it("is not taken by another session", () => {
		requestReviewerTab("sess-1");
		expect(takeReviewerTabRequest("sess-2")).toBe(false);
		expect(takeReviewerTabRequest("sess-1")).toBe(true);
	});
});
