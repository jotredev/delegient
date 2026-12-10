import { act, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createFakeChart, giveElementsSize, stubResizeObserver, type FakeChart } from "./echarts-test-utils";

const hoisted = vi.hoisted(() => ({ charts: [] as unknown[], init: vi.fn(), use: vi.fn() }));
vi.mock("echarts/core", () => ({ init: hoisted.init, use: hoisted.use }));
vi.mock("echarts/charts", () => ({ BarChart: "BarChart", CustomChart: "CustomChart" }));
vi.mock("echarts/components", () => ({ DataZoomInsideComponent: "DataZoom", GridComponent: "Grid", MarkLineComponent: "MarkLine", TooltipComponent: "Tooltip" }));
vi.mock("echarts/renderers", () => ({ CanvasRenderer: "Canvas" }));

import { BaseChart } from "./BaseChart";

let restoreSize: () => void;
let resize: ReturnType<typeof stubResizeObserver>;
const charts = () => hoisted.charts as FakeChart[];

beforeEach(() => {
	hoisted.charts.length = 0;
	hoisted.init.mockImplementation(() => {
		const chart = createFakeChart();
		hoisted.charts.push(chart);
		return chart;
	});
	restoreSize = giveElementsSize();
	resize = stubResizeObserver();
});
afterEach(() => {
	restoreSize();
	resize.restore();
	vi.clearAllMocks();
});

const option = (name: string) => ({ series: [{ name }] });

describe("BaseChart", () => {
	it("registers only the modules the charts need", () => {
		expect(hoisted.use).toHaveBeenCalledWith(["BarChart", "CustomChart", "DataZoom", "Grid", "MarkLine", "Tooltip", "Canvas"]);
	});

	it("exposes a labelled image and draws the option on one instance with the canvas renderer", () => {
		render(<BaseChart ariaLabel="Línea de tiempo" height={120} option={option("a")} />);
		expect(screen.getByRole("img", { name: "Línea de tiempo" })).toBeTruthy();
		expect(hoisted.init).toHaveBeenCalledTimes(1);
		expect(hoisted.init.mock.calls[0]?.[2]).toEqual({ renderer: "canvas" });
		expect(charts()[0]?.setOption).toHaveBeenCalledTimes(1);
	});

	it("updates the same instance when the option changes", () => {
		const { rerender } = render(<BaseChart ariaLabel="x" height={120} option={option("a")} />);
		rerender(<BaseChart ariaLabel="x" height={120} option={option("b")} />);
		expect(hoisted.init).toHaveBeenCalledTimes(1);
		const calls = charts()[0]?.setOption.mock.calls ?? [];
		expect(calls).toHaveLength(2);
		expect(calls[1]?.[0]).toEqual(option("b"));
		expect(calls[1]?.[1]).toMatchObject({ notMerge: true });
	});

	it("merges updates when asked, keeping the person's zoom", () => {
		const { rerender } = render(<BaseChart ariaLabel="x" height={120} mergeUpdates option={option("a")} />);
		rerender(<BaseChart ariaLabel="x" height={120} mergeUpdates option={option("b")} />);
		expect(charts()[0]?.setOption.mock.calls[1]?.[1]).toMatchObject({ notMerge: false, replaceMerge: ["series"] });
	});

	it("resizes with the container and disposes on unmount", () => {
		const { unmount } = render(<BaseChart ariaLabel="x" height={120} option={option("a")} />);
		act(() => resize.fire());
		expect(charts()[0]?.resize).toHaveBeenCalledTimes(1);
		unmount();
		expect(charts()[0]?.dispose).toHaveBeenCalledTimes(1);
		expect(resize.observers()).toBe(0);
	});

	it("waits for a real size before creating the instance", () => {
		restoreSize();
		restoreSize = giveElementsSize(0, 0);
		render(<BaseChart ariaLabel="x" height={120} option={option("a")} />);
		expect(hoisted.init).not.toHaveBeenCalled();
		restoreSize();
		restoreSize = giveElementsSize(300, 100);
		act(() => resize.fire());
		expect(hoisted.init).toHaveBeenCalledTimes(1);
	});

	it("creates the instance again when the app theme changes", async () => {
		document.documentElement.setAttribute("data-theme", "dark");
		render(<BaseChart ariaLabel="x" height={120} option={option("a")} />);
		expect(hoisted.init).toHaveBeenCalledTimes(1);
		await act(async () => {
			document.documentElement.setAttribute("data-theme", "light");
			await new Promise((resolve) => setTimeout(resolve, 0));
		});
		expect(charts()[0]?.dispose).toHaveBeenCalledTimes(1);
		expect(hoisted.init).toHaveBeenCalledTimes(2);
		document.documentElement.removeAttribute("data-theme");
	});

	it("shows a placeholder of the same height and no instance while the option is null", () => {
		const { container } = render(<BaseChart ariaLabel="x" emptyLabel="Sin datos" height={96} option={null} />);
		expect(screen.getByText("Sin datos")).toBeTruthy();
		expect((container.firstChild as HTMLElement).style.height).toBe("96px");
		expect(hoisted.init).not.toHaveBeenCalled();
	});

	it("shows the error label instead of drawing", () => {
		render(<BaseChart ariaLabel="x" errorLabel="No se pudo dibujar" height={96} option={option("a")} />);
		expect(screen.getByText("No se pudo dibujar")).toBeTruthy();
		expect(hoisted.init).not.toHaveBeenCalled();
	});

	it("reports the clicked item", () => {
		const onItemClick = vi.fn();
		render(<BaseChart ariaLabel="x" height={120} onItemClick={onItemClick} option={option("a")} />);
		charts()[0]?.handlers.click?.({ data: { itemId: "s1" }, dataIndex: 2, name: "Trabajando" });
		expect(onItemClick).toHaveBeenCalledWith({ data: { itemId: "s1" }, dataIndex: 2, name: "Trabajando" });
	});

	it("turns animation off under reduced motion", () => {
		const original = window.matchMedia;
		window.matchMedia = ((query: string) => ({ addEventListener: () => undefined, matches: query.includes("reduce"), removeEventListener: () => undefined })) as unknown as typeof window.matchMedia;
		render(<BaseChart ariaLabel="x" height={120} option={{ animation: true, series: [] }} />);
		expect(charts()[0]?.setOption.mock.calls[0]?.[0]).toMatchObject({ animation: false });
		window.matchMedia = original;
	});

	it("forwards ⌘ + wheel as ctrl + wheel", () => {
		const { container } = render(<BaseChart ariaLabel="x" height={120} metaWheelZoom option={option("a")} />);
		const target = container.querySelector("[role=img]") as HTMLElement;
		const seen: boolean[] = [];
		target.addEventListener("wheel", (event) => seen.push((event as WheelEvent).ctrlKey));
		target.dispatchEvent(new WheelEvent("wheel", { bubbles: true, cancelable: true, deltaY: -10, metaKey: true }));
		expect(seen).toEqual([true]);
	});
});
