import { Panel, useReactFlow, useViewport } from "@xyflow/react";
import { useReducedMotion } from "motion/react";
import { useTranslation } from "react-i18next";
import { Maximize2, Minus, Plus } from "@/components/app-icons";
import type { MapOrientation } from "../../lib/workflow-graph";
import { FIT_MIN_ZOOM } from "../../lib/workflow-layout";
import { Button } from "../ui/button";
import { Tooltip, TooltipContent, TooltipTrigger } from "../ui/tooltip";

export const WORKFLOW_MIN_ZOOM = 0.4;
export const WORKFLOW_MAX_ZOOM = 1.5;
export const WORKFLOW_FIT_PADDING_PX = 24;
const FIT_DURATION_MS = 150;

/** Fit the map, never below the readable minimum of the orientation. */
export function fitOptions(orientation: MapOrientation, reduceMotion: boolean) {
	return {
		minZoom: FIT_MIN_ZOOM[orientation],
		maxZoom: 1,
		padding: WORKFLOW_FIT_PADDING_PX,
		duration: reduceMotion ? 0 : FIT_DURATION_MS,
	};
}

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
export function WorkflowControls({ orientation }: { orientation: MapOrientation }) {
	const { t } = useTranslation();
	const { zoomIn, zoomOut, fitView } = useReactFlow();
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
				<ControlButton disabled={zoom <= WORKFLOW_MIN_ZOOM} label={t("workflow.controls.zoomOut")} onClick={() => void zoomOut({ duration })}>
					<Minus aria-hidden="true" className={iconClass} />
				</ControlButton>
				<ControlButton label={t("workflow.controls.fit")} onClick={() => void fitView(fitOptions(orientation, reduceMotion))}>
					<Maximize2 aria-hidden="true" className={iconClass} />
				</ControlButton>
			</div>
		</Panel>
	);
}
