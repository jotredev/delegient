import { lazy } from "react";

/**
 * The only way product code reaches a chart. ECharts sits behind these dynamic imports, so it ships in its own
 * chunk that loads when a tab with a chart first opens. Wrap each in `ChartSlot` (Suspense + error boundary).
 */
export const LazyTimelineChart = lazy(() => import("./TimelineChart").then((module) => ({ default: module.TimelineChart })));
export const LazyStackedBarChart = lazy(() => import("./StackedBarChart").then((module) => ({ default: module.StackedBarChart })));
