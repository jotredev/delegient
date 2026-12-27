import { animate, stagger } from "motion";
import { useReducedMotion } from "motion/react";
import { useLayoutEffect, useRef, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { cn } from "../../../lib/utils";
import { CloseButton } from "../../ui/close-button";
import { Tooltip, TooltipContent, TooltipTrigger } from "../../ui/tooltip";
import { PANEL_MOTION } from "./panel-motion";

export type PanelLayout = "beside" | "below" | "sheet";

/**
 * The shell of every workflow panel: the lane surface, the header (eyebrow, title, status chips,
 * who runs it), the optional tab bar and the body. The pane scrolls by wheel, trackpad or keyboard
 * with no visible scrollbar. The parent mounts it once per selected node, and on that mount the header,
 * the tab bar and the sections rise 8 px and fade in, 30 ms apart (the mockup's entrance); a tab change
 * never replays it, and reduced motion skips it. The slot's own slide lives in `PanelSlot`.
 * `.workflow-map` brings the board's `--sb-*` palette to this subtree.
 */
export function PanelFrame({ title, eyebrow, chips, meta, tabs, layout, fill = false, onClose, children }: {
	title: ReactNode;
	eyebrow?: ReactNode;
	chips?: ReactNode;
	meta?: ReactNode;
	tabs?: ReactNode;
	layout: PanelLayout;
	/** The body takes the panel's remaining height and scrolls itself (the pane scrolls only when too short for it). */
	fill?: boolean;
	onClose: () => void;
	children: ReactNode;
}) {
	const { t } = useTranslation();
	const scrollRef = useRef<HTMLDivElement>(null);
	const reduce = useReducedMotion();
	// Mount only: the parent remounts the frame for another node, so this is keyed on the node, not on the tab.
	useLayoutEffect(() => {
		const scroll = scrollRef.current;
		if (reduce || !scroll) return;
		const blocks = Array.from(scroll.children).flatMap((child) => {
			const sections = Array.from(child.querySelectorAll<HTMLElement>("[data-panel-section]"));
			return sections.length > 0 ? sections : [child as HTMLElement];
		});
		const { riseDy, duration, ease, stagger: gap } = PANEL_MOTION.content;
		const controls = animate(blocks, { opacity: [0, 1], y: [riseDy, 0] }, { duration, ease, delay: stagger(gap) });
		return () => controls.stop();
		// eslint-disable-next-line react-hooks/exhaustive-deps
	}, []);
	return (
		<aside
			aria-label={t("workflow.detail.title")}
			className={cn("workflow-map flex size-full min-h-0 min-w-0 flex-col overflow-hidden rounded-[18px] bg-(--sb-lane)")}
			data-panel-layout={layout}
			data-testid="workflow-detail-panel"
		>
			<div className={cn("scrollbar-none min-h-0 flex-1 overflow-y-auto overflow-x-hidden px-4 pt-4", fill ? "flex flex-col pb-4" : "pb-6")} data-panel-scroll="" ref={scrollRef}>
				<header className="flex shrink-0 flex-col gap-2 px-1 pb-1.5">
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
				{tabs ? <div className="shrink-0">{tabs}</div> : null}
				{fill ? <div className="flex min-h-0 flex-[1_0_20rem] flex-col">{children}</div> : children}
			</div>
		</aside>
	);
}
