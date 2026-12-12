import { Component, Suspense, type ReactNode } from "react";
import { captureRendererException } from "../../lib/telemetry";
import { ChartPlaceholder } from "./ChartPlaceholder";

type BoundaryProps = { fallback: ReactNode; children: ReactNode };

class ChartErrorBoundary extends Component<BoundaryProps, { failed: boolean }> {
	state = { failed: false };

	static getDerivedStateFromError() {
		return { failed: true };
	}

	componentDidCatch(error: Error) {
		void captureRendererException(error, { operation: "chart", source: "react-error-boundary" });
	}

	render() {
		return this.state.failed ? this.props.fallback : this.props.children;
	}
}

/**
 * Where a lazily loaded chart goes: a placeholder of the chart's height while its chunk loads, and again
 * (with `errorLabel`) if the chunk or the chart fails, so one broken chart never takes the panel down.
 */
export function ChartSlot({ height, loadingLabel, errorLabel, children }: { height: number | string; loadingLabel: string; errorLabel: string; children: ReactNode }) {
	return (
		<ChartErrorBoundary fallback={<ChartPlaceholder height={height}>{errorLabel}</ChartPlaceholder>}>
			<Suspense fallback={<ChartPlaceholder height={height}>{loadingLabel}</ChartPlaceholder>}>{children}</Suspense>
		</ChartErrorBoundary>
	);
}
