import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { cn } from "../../../lib/utils";
import { CloseButton } from "../../ui/close-button";
import { Tooltip, TooltipContent, TooltipTrigger } from "../../ui/tooltip";

export type PanelWidth = "default" | "wide";
export type PanelLayout = "beside" | "below" | "sheet";

/**
 * The shell of every workflow panel: the lane surface, the header (eyebrow, title, status chips,
 * who runs it), the optional tab bar and the body. The pane scrolls by wheel, trackpad or keyboard
 * with no visible scrollbar. The panel and its content appear in their final state: no entrance motion.
 * `.workflow-map` brings the board's `--sb-*` palette to this subtree.
 */
export function PanelFrame({ title, eyebrow, chips, meta, tabs, width, layout, onClose, children }: {
	title: ReactNode;
	eyebrow?: ReactNode;
	chips?: ReactNode;
	meta?: ReactNode;
	tabs?: ReactNode;
	width: PanelWidth;
	layout: PanelLayout;
	onClose: () => void;
	children: ReactNode;
}) {
	const { t } = useTranslation();
	return (
		<aside
			aria-label={t("workflow.detail.title")}
			className={cn("workflow-map flex size-full min-h-0 min-w-0 flex-col overflow-hidden rounded-[18px] bg-(--sb-lane)")}
			data-panel-layout={layout}
			data-panel-width={width}
			data-testid="workflow-detail-panel"
		>
			<div className="scrollbar-none min-h-0 flex-1 overflow-y-auto overflow-x-hidden px-4 pb-6 pt-4" data-panel-scroll="">
				<header className="flex flex-col gap-2 px-1 pb-1.5">
					<div className="flex items-center gap-2">
						<span className="min-w-0 flex-1 truncate font-mono text-xs text-muted-foreground">{eyebrow}</span>
						<Tooltip>
							<TooltipTrigger asChild>
								<CloseButton aria-label={t("workflow.detail.close")} onClick={onClose} size="icon-sm" />
							</TooltipTrigger>
							<TooltipContent>{t("workflow.detail.close")}</TooltipContent>
						</Tooltip>
					</div>
					<h2 className="text-lg font-medium leading-snug [overflow-wrap:anywhere]">{title}</h2>
					{chips ? <div className="flex flex-wrap items-center gap-2">{chips}</div> : null}
					{meta ? <div className="flex flex-col gap-0.5 text-control text-muted-foreground">{meta}</div> : null}
				</header>
				{tabs}
				{children}
			</div>
		</aside>
	);
}
