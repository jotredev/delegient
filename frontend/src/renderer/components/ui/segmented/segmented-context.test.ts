import type * as React from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useSegmentedContext } from "./segmented-context";

// Value the mocked `useContext` returns.
const mocks = vi.hoisted(() => ({ context: null as { display: string; value: string } | null }));

vi.mock("react", async (importOriginal) => {
	const actual = await importOriginal<typeof React>();
	return { ...actual, useContext: () => mocks.context };
});

describe("useSegmentedContext", () => {
	beforeEach(() => {
		mocks.context = null;
	});

	it("returns the context of the selector", () => {
		mocks.context = { display: "reveal", value: "a" };
		expect(useSegmentedContext()).toEqual({ display: "reveal", value: "a" });
	});

	it("throws outside a Segmented", () => {
		expect(() => useSegmentedContext()).toThrow("SegmentedItem must be used inside Segmented.");
	});
});
