import type { Edge, EdgeProps } from "@xyflow/react";
import { useRef } from "react";
import { busPath, curvePath, railPath, spinePath } from "../../lib/workflow-edge-paths";
import type { MapEdgeData } from "../../lib/workflow-graph";
import { useWorkflowMap } from "./WorkflowMapContext";
import { WorkflowPulses } from "./WorkflowPulses";

export type FlowEdge = Edge<MapEdgeData>;

const NEUTRAL = "var(--wf-edge)";
const MERGED = "var(--sb-purple)";
const CHANGES = "var(--sb-coral)";

/** One connection: a plain path, dotted handles at both ends (drawn by the cards), no arrowheads. */
export function WorkflowEdge({ id, source, target, sourceX, sourceY, targetX, targetY, data }: EdgeProps<FlowEdge>) {
	const { orientation, railX, bus, hoveredId, focus } = useWorkflowMap();
	const pathRef = useRef<SVGPathElement>(null);
	if (!data) return null;
	const a = { x: sourceX, y: sourceY };
	const b = { x: targetX, y: targetY };
	let d: string;
	if (orientation === "vertical") d = data.kind === "merge" ? railPath(a, b, railX) : spinePath(a, b);
	else if (bus && data.kind === "plan") d = busPath(a, b, bus.plan);
	// Drawn from the shared end, so the dashes of the overlapping merge lines stay in step.
	else if (bus && data.kind === "merge") d = busPath(b, a, bus.merge);
	// The returning dots travel from the reviewer back to its worker.
	else if (data.pulse === "return") d = curvePath(b, a);
	else d = curvePath(a, b);

	const merged = data.kind === "merge" || data.kind === "review" || data.kind === "tail" ? data.integrated : false;
	const stroke = data.changes ? CHANGES : merged ? MERGED : NEUTRAL;
	const width = data.changes ? 1.75 : merged ? 2 : 1.5;
	// Merge lines are dashed until the worker is integrated.
	const dashed = data.kind === "merge" && !data.integrated;
	const hoverDimmed = hoveredId !== null && source !== hoveredId && target !== hoveredId;
	const focusDimmed = hoveredId === null && focus !== null && !focus.has(source) && !focus.has(target);
	const dimmed = hoverDimmed ? ("true" as const) : focusDimmed ? ("focus" as const) : undefined;
	return (
		<>
			<path
				className="wf-edge"
				d={d}
				data-dimmed={dimmed}
				data-edge-id={id}
				data-edge-kind={data.kind}
				fill="none"
				ref={pathRef}
				stroke={stroke}
				strokeDasharray={dashed ? "5 4" : undefined}
				strokeWidth={width}
			/>
			{data.pulse !== "none" ? <WorkflowPulses d={d} dimmed={dimmed} pathRef={pathRef} tone={data.pulse} /> : null}
		</>
	);
}
