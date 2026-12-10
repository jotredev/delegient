import { use as registerModules, init, type EChartsCoreOption, type EChartsType } from "echarts/core";
import { BarChart, CustomChart } from "echarts/charts";
import { DataZoomInsideComponent, GridComponent, MarkLineComponent, TooltipComponent } from "echarts/components";
import { CanvasRenderer } from "echarts/renderers";
import { useEffect, useRef, useSyncExternalStore, type RefObject } from "react";

// Only what the charts in this folder draw; the rest of ECharts stays out of the bundle.
registerModules([BarChart, CustomChart, DataZoomInsideComponent, GridComponent, MarkLineComponent, TooltipComponent, CanvasRenderer]);

/** What a click on a data item reports. */
export type ChartItemClick = { name: string; dataIndex: number; data: unknown };

export type UseEChartsSettings = {
	/** Changes when the app theme does: the instance is created again so every colour is read again. */
	themeKey?: string;
	/** Runs each time an instance is created, to attach handlers of its own. */
	onInit?: (chart: EChartsType) => void;
	onItemClick?: (item: ChartItemClick) => void;
	/** Updates merge into the instance instead of replacing it, so a zoom the person made survives a data refresh. */
	merge?: boolean;
	/** Also zoom on ⌘ + wheel: ECharts only knows ctrl, shift and alt. */
	metaWheelZoom?: boolean;
};

const REDUCED = "(prefers-reduced-motion: reduce)";

function subscribeMotion(listener: () => void) {
	const query = typeof window.matchMedia === "function" ? window.matchMedia(REDUCED) : null;
	query?.addEventListener?.("change", listener);
	return () => query?.removeEventListener?.("change", listener);
}

const reducedMotionNow = () => (typeof window.matchMedia === "function" ? Boolean(window.matchMedia(REDUCED)?.matches) : false);

/** Re-sends a ⌘ + wheel as a ctrl + wheel, which is the one ECharts zooms on. */
function forwardMetaWheel(container: HTMLElement) {
	const onWheel = (event: WheelEvent) => {
		if (!event.metaKey || event.ctrlKey || !event.target) return;
		event.preventDefault();
		event.stopPropagation();
		event.target.dispatchEvent(
			new WheelEvent("wheel", { bubbles: true, cancelable: true, clientX: event.clientX, clientY: event.clientY, ctrlKey: true, deltaMode: event.deltaMode, deltaX: event.deltaX, deltaY: event.deltaY }),
		);
	};
	container.addEventListener("wheel", onWheel, { capture: true, passive: false });
	return () => container.removeEventListener("wheel", onWheel, { capture: true });
}

/**
 * Owns one ECharts instance for the element in the returned ref.
 * - The instance is created once the element has a size, again when `themeKey` changes, and disposed on unmount.
 * - A new `option` goes through `setOption` on the same instance; `null` disposes it and waits.
 * - The size follows the element through a ResizeObserver.
 * - Animation is off whenever the person prefers reduced motion.
 */
export function useECharts<T extends HTMLElement>(option: EChartsCoreOption | null, settings: UseEChartsSettings = {}): RefObject<T | null> {
	const { themeKey = "", merge = false, metaWheelZoom = false } = settings;
	const containerRef = useRef<T>(null);
	const updateRef = useRef<(() => void) | null>(null);
	const appliedRef = useRef<{ option: EChartsCoreOption; reduced: boolean } | null>(null);
	const latest = useRef({ ...settings, option });
	latest.current = { ...settings, option };
	const reduced = useSyncExternalStore(subscribeMotion, reducedMotionNow, () => false);
	const ready = option !== null;

	useEffect(() => {
		const container = containerRef.current;
		if (!container || !ready) return undefined;
		const apply = (chart: EChartsType) => {
			const { option: next, merge: mergeNow } = latest.current;
			if (!next) return;
			const previous = appliedRef.current;
			if (previous?.option === next && previous.reduced === reduced) return;
			appliedRef.current = { option: next, reduced };
			chart.setOption(reduced ? { ...next, animation: false } : next, { notMerge: !mergeNow, replaceMerge: mergeNow ? ["series"] : undefined });
		};
		let chart: EChartsType | null = null;
		// An instance created in a zero-size box draws nothing and warns, so it waits for the first real size.
		const mount = () => {
			if (chart || container.clientWidth === 0 || container.clientHeight === 0) return;
			chart = init(container, undefined, { renderer: "canvas" });
			appliedRef.current = null;
			latest.current.onInit?.(chart);
			chart.on("click", (params) => {
				const { name, dataIndex, data } = params as { name?: string; dataIndex?: number; data?: unknown };
				latest.current.onItemClick?.({ data, dataIndex: dataIndex ?? -1, name: name ?? "" });
			});
			apply(chart);
		};
		const observer = new ResizeObserver(() => {
			if (chart) chart.resize();
			else mount();
		});
		observer.observe(container);
		const stopWheel = metaWheelZoom ? forwardMetaWheel(container) : undefined;
		mount();
		// Later option changes reuse this instance.
		const update = () => {
			if (chart) apply(chart);
		};
		updateRef.current = update;
		return () => {
			updateRef.current = null;
			stopWheel?.();
			observer.disconnect();
			chart?.dispose();
			appliedRef.current = null;
		};
	}, [themeKey, ready, metaWheelZoom, reduced]);

	useEffect(() => {
		updateRef.current?.();
	}, [option, merge]);

	return containerRef;
}
