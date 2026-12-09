import { Handle, Position, type NodeProps } from "@xyflow/react";
import { useTranslation } from "react-i18next";
import { GitMerge } from "@/components/app-icons";
import { cn } from "../../lib/utils";
import { Tooltip, TooltipContent, TooltipTrigger } from "../ui/tooltip";
import { useNodeInteraction } from "./WorkflowNodeShell";
import type { FlowNode } from "./WorkflowMapContext";

/** The end point: a circle with the default branch under it. Done turns it the merged colour. */
export function EndNode({ id, data }: NodeProps<FlowNode>) {
	const { t } = useTranslation();
	const { selected, dimmed, open, hoverProps, tabIndex } = useNodeInteraction(id);
	if (data.kind !== "end") return null;
	const done = data.plan.status === "integrated";
	const label = t(done ? "workflow.end.done" : "workflow.end.pending");
	return (
		<div
			className={cn("wf-dim pointer-events-auto relative grid size-[52px] place-items-center rounded-full", done ? "text-(--sb-purple)" : "text-muted-foreground")}
			data-dimmed={dimmed ? "true" : undefined}
			data-selected={selected ? "true" : undefined}
			data-workflow-node={id}
			style={{ boxShadow: `inset 0 0 0 2px ${selected ? "var(--color-foreground)" : done ? "var(--sb-purple)" : "var(--wf-strong)"}` }}
			{...hoverProps}
		>
			<Handle className="wf-handle" id="in" isConnectable={false} position={Position.Left} type="target" />
			<Tooltip>
				<TooltipTrigger asChild>
					<button
						aria-label={label}
						aria-pressed={selected}
						className="absolute inset-0 cursor-pointer rounded-full focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring"
						onClick={open}
						tabIndex={tabIndex}
						type="button"
					/>
				</TooltipTrigger>
				<TooltipContent side="right">{label}</TooltipContent>
			</Tooltip>
			<GitMerge aria-hidden="true" className="pointer-events-none size-5" />
			<span className="pointer-events-none absolute left-1/2 top-full mt-1.5 -translate-x-1/2 whitespace-nowrap font-mono text-xs text-muted-foreground">
				{data.plan.defaultBranch}
			</span>
		</div>
	);
}
