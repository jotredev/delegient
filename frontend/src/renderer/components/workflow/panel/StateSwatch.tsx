import { segmentColor } from "../../../lib/workflow-time-model";
import { cn } from "../../../lib/utils";

/** The colour chip of a time state: a filled square, or a dashed outline for stopped time (a gap that does not count). */
export function StateSwatch({ state }: { state: string }) {
	const stopped = state === "stopped";
	return (
		<span
			aria-hidden="true"
			className={cn("size-2.5 shrink-0 rounded-[3px]", stopped && "border border-dashed")}
			style={stopped ? { borderColor: segmentColor(state) } : { background: segmentColor(state) }}
		/>
	);
}
