import { EdgeLabelRenderer, type Edge, type EdgeProps } from "@xyflow/react";
import { useRef } from "react";
import { useTranslation } from "react-i18next";
import { busPath, curvePath, railPath, returnPath, spinePath } from "../../lib/workflow-edge-paths";
import type { MapEdgeData } from "../../lib/workflow-graph";
import { useWorkflowMap } from "./WorkflowMapContext";
import { WorkflowPulses } from "./WorkflowPulses";

export type FlowEdge = Edge<MapEdgeData>;

const NEUTRAL = "var(--wf-edge)";
const MERGED = "var(--sb-purple)";
const RETURN = "var(--sb-coral)";

/** One connection: a plain path, dotted handles at both ends (drawn by the cards), no arrowheads. */
export function WorkflowEdge({ id, source, target, sourceX, sourceY, targetX, targetY, data }: EdgeProps<FlowEdge>) {
	const { t } = useTranslation();
	const { orientation, railX, bus, hoveredId, focus } = useWorkflowMap();
	const pathRef = useRef<SVGPathElement>(null);
	if (!data) return null;
	const a = { x: sourceX, y: sourceY };
	const b = { x: targetX, y: targetY };
	const loop = data.kind === "return" ? returnPath(a, b) : null;
	let d: string;
	if (loop) d = loop.d;
	else if (orientation === "vertical") d = data.kind === "merge" ? railPath(a, b, railX) : spinePath(a, b);
	else if (bus && data.kind === "plan") d = busPath(a, b, bus.plan);
	// Drawn from the shared end, so the dashes of the overlapping merge lines stay in step.
	else if (bus && data.kind === "merge") d = busPath(b, a, bus.merge);
	else d = curvePath(a, b);

	const merged = data.kind === "merge" || data.kind === "review" || data.kind === "tail" ? data.integrated : false;
	const stroke = data.kind === "return" ? RETURN : merged ? MERGED : NEUTRAL;
	const width = data.kind === "return" ? 1.75 : merged ? 2 : 1.5;
	// Merge lines are dashed until the worker is integrated; the return line is always dashed.
	const dashed = data.kind === "return" || (data.kind === "merge" && !data.integrated);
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
			{loop && data.workerNumber !== undefined ? (
				<EdgeLabelRenderer>
					<div
						className="wf-return-label wf-edge pointer-events-none absolute left-0 top-0 inline-flex items-center whitespace-nowrap rounded-full px-2.5 py-[3px] text-xs font-medium"
						data-dimmed={dimmed}
						data-workflow-return-label=""
						style={{ transform: `translate(-50%, -50%) translate(${loop.label.x}px, ${loop.label.y}px)` }}
					>
						{t("workflow.return.label", { number: data.workerNumber })}
					</div>
				</EdgeLabelRenderer>
			) : null}
			{data.pulse !== "none" ? <WorkflowPulses d={d} dimmed={dimmed} pathRef={pathRef} tone={data.pulse} /> : null}
		</>
	);
}
