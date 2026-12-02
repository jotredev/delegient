import { act, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { aoBridge } from "../lib/bridge";
import { useAppZoom } from "./useAppZoom";

let factor = 1;

describe("useAppZoom", () => {
	beforeEach(() => {
		factor = 1;
		vi.spyOn(aoBridge.app, "getZoomFactor").mockImplementation(() => factor);
		vi.spyOn(aoBridge.app, "zoomBy").mockImplementation((direction: 1 | -1) => {
			factor = Math.round(factor * (direction > 0 ? 1.095 : 1 / 1.095) * 1000) / 1000;
		});
	});
	afterEach(() => vi.restoreAllMocks());

	it("steps the zoom in and out from the controls", () => {
		const { result } = renderHook(() => useAppZoom());
		expect(result.current.percent).toBe(100);
		act(() => result.current.zoomIn());
		expect(aoBridge.app.zoomBy).toHaveBeenLastCalledWith(1);
		expect(result.current.percent).toBe(110);
		act(() => result.current.zoomOut());
		expect(aoBridge.app.zoomBy).toHaveBeenLastCalledWith(-1);
		expect(result.current.percent).toBe(100);
	});

	it("stops at the bounds", () => {
		factor = 2.27;
		const { result } = renderHook(() => useAppZoom());
		expect(result.current.canZoomIn).toBe(false);
		expect(result.current.canZoomOut).toBe(true);
		act(() => {
			factor = 0.58;
			window.dispatchEvent(new Event("resize"));
		});
		expect(result.current.canZoomOut).toBe(false);
		expect(result.current.canZoomIn).toBe(true);
	});
});
