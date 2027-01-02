import { Panel, useReactFlow, useViewport } from "@xyflow/react";
import { useReducedMotion } from "motion/react";
import { useTranslation } from "react-i18next";
import { Maximize2, Minus, Plus } from "@/components/app-icons";
import { Button } from "../ui/button";
import { Tooltip, TooltipContent, TooltipTrigger } from "../ui/tooltip";

export const WORKFLOW_MIN_ZOOM = 0.4;
export const WORKFLOW_MAX_ZOOM = 1.5;
const FIT_DURATION_MS = 150;

function ControlButton({ label, disabled, onClick, children }: { label: string; disabled?: boolean; onClick: () => void; children: React.ReactNode }) {
	return (
		<Tooltip>
			<TooltipTrigger asChild>
				<Button aria-label={label} className="rounded-none" disabled={disabled} onClick={onClick} size="icon-sm" variant="ghost">
					{children}
				</Button>
			</TooltipTrigger>
			<TooltipContent side="right">{label}</TooltipContent>
		</Tooltip>
	);
}

/** Zoom in, zoom out and fit, bottom left, as the mockup's small stack. */
/** `onFit` shows the whole map (anchored to the top when it is taller than the pane); see the map. */
export function WorkflowControls({ onFit, minZoom = WORKFLOW_MIN_ZOOM }: { onFit: (duration: number) => void; minZoom?: number }) {
	const { t } = useTranslation();
	const { zoomIn, zoomOut } = useReactFlow();
	const { zoom } = useViewport();
	const reduceMotion = useReducedMotion() ?? false;
	const duration = reduceMotion ? 0 : FIT_DURATION_MS;
	const iconClass = "size-icon-sm";
	return (
		<Panel position="bottom-left">
			<div aria-label={t("workflow.controls.aria")} className="flex flex-col overflow-hidden rounded-[10px] bg-(--sb-card)" role="group">
				<ControlButton disabled={zoom >= WORKFLOW_MAX_ZOOM} label={t("workflow.controls.zoomIn")} onClick={() => void zoomIn({ duration })}>
					<Plus aria-hidden="true" className={iconClass} />
				</ControlButton>
				<ControlButton disabled={zoom <= minZoom} label={t("workflow.controls.zoomOut")} onClick={() => void zoomOut({ duration })}>
					<Minus aria-hidden="true" className={iconClass} />
				</ControlButton>
				<ControlButton label={t("workflow.controls.fit")} onClick={() => onFit(duration)}>
					<Maximize2 aria-hidden="true" className={iconClass} />
				</ControlButton>
			</div>
		</Panel>
	);
}
