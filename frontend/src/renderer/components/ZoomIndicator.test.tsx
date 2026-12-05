import { act, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { aoBridge } from "../lib/bridge";
import { ZoomIndicator } from "./ZoomIndicator";

let factor = 1;

describe("ZoomIndicator", () => {
	beforeEach(() => {
		factor = 1;
		vi.spyOn(aoBridge.app, "getZoomFactor").mockImplementation(() => factor);
		vi.spyOn(aoBridge.app, "resetZoom").mockImplementation(() => {
			factor = 1;
		});
	});
	afterEach(() => {
		vi.restoreAllMocks();
		vi.useRealTimers();
	});

	const zoomTo = (next: number) =>
		act(() => {
			factor = next;
			window.dispatchEvent(new Event("resize"));
		});

	it("stays hidden until the zoom changes", () => {
		render(<ZoomIndicator />);
		expect(screen.queryByTestId("zoom-indicator")).toBeNull();
	});

	it("says the new zoom with a reset, and resets to 100%", async () => {
		render(<ZoomIndicator />);
		zoomTo(1.095);
		expect(await screen.findByTestId("zoom-indicator")).toHaveTextContent("110%");
		await userEvent.click(screen.getByRole("button", { name: "Reset" }));
		expect(aoBridge.app.resetZoom).toHaveBeenCalledTimes(1);
		expect(screen.getByTestId("zoom-indicator")).toHaveTextContent("100%");
		expect(screen.queryByRole("button", { name: "Reset" })).toBeNull();
	});

	it("hides on its own after a moment", async () => {
		vi.useFakeTimers();
		render(<ZoomIndicator />);
		zoomTo(1.25);
		expect(screen.getByTestId("zoom-indicator")).toHaveTextContent("125%");
		await act(async () => {
			vi.advanceTimersByTime(2500);
		});
		vi.useRealTimers();
		await vi.waitFor(() => expect(screen.queryByTestId("zoom-indicator")).toBeNull());
	});
});
