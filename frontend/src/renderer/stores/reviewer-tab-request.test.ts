import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { REVIEWER_TAB_REQUEST_TTL_MS, requestReviewerTab, takeReviewerTabRequest, useReviewerTabRequestStore } from "./reviewer-tab-request";

describe("reviewer tab request", () => {
	beforeEach(() => useReviewerTabRequestStore.setState({ sessionId: null, requestedAt: 0 }));
	afterEach(() => vi.useRealTimers());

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

	it("expires, so a later visit to the session does not jump to its reviewer", () => {
		vi.useFakeTimers();
		requestReviewerTab("sess-1");
		vi.advanceTimersByTime(REVIEWER_TAB_REQUEST_TTL_MS + 1);
		expect(takeReviewerTabRequest("sess-1")).toBe(false);
		expect(useReviewerTabRequestStore.getState().sessionId).toBeNull();
	});
});
