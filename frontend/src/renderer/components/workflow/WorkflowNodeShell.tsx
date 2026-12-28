import { Handle, Position, useUpdateNodeInternals } from "@xyflow/react";
import { useEffect, useLayoutEffect, useRef, type CSSProperties, type ReactNode } from "react";
import { cn } from "../../lib/utils";
import type { MapNodeKind, MapOrientation } from "../../lib/workflow-graph";
import { LINK_Y, NODE_WIDTH } from "../../lib/workflow-layout";
import { useWorkflowMap } from "./WorkflowMapContext";

export type HandleSpec = {
	id: string;
	type: "source" | "target";
	position: Position;
	tone?: "default" | "return";
	style?: CSSProperties;
};

/** Where each end of a line meets a card. Vertical layout hides the dots but keeps them for the lines. */
export function handlesFor(kind: MapNodeKind, orientation: MapOrientation, options: { returnHandle?: "in" | "out" } = {}): HandleSpec[] {
	const spine: CSSProperties = { left: 14, transform: "translate(-50%, 50%)" };
	const specs: HandleSpec[] =
		orientation === "vertical"
			? [
					{ id: "in", type: "target", position: Position.Left },
					...(kind === "end" ? [] : [{ id: "out-spine", type: "source", position: Position.Bottom, style: spine } as const]),
					...(kind === "reviewer" ? [{ id: "out-rail", type: "source", position: Position.Right } as const] : []),
					...(kind === "final" ? [{ id: "in-rail", type: "target", position: Position.Right } as const] : []),
				]
			: [
					{ id: "in", type: "target", position: Position.Left },
					...(kind === "end" ? [] : [{ id: "out", type: "source", position: Position.Right } as const]),
				];
	if (orientation === "horizontal" && options.returnHandle === "in") {
		specs.push({ id: "ret-in", type: "target", position: Position.Bottom, tone: "return" });
	}
	if (orientation === "horizontal" && options.returnHandle === "out") {
		specs.push({ id: "ret-out", type: "source", position: Position.Bottom, tone: "return" });
	}
	if (orientation === "horizontal") {
		// Side lines meet every card at the same depth, so they stay straight whatever its height.
		for (const spec of specs) if (spec.id === "in" || spec.id === "out") spec.style = { top: LINK_Y };
	}
	return specs;
}

export type NodeShellProps = {
	/** Map id, set as `data-workflow-node`. */
	id: string;
	kind: MapNodeKind;
	/** Accessible name of the card's overlay button. */
	label: string;
	/** Id of card text that the overlay button reads after its name. */
	describedBy?: string;
	handles: readonly HandleSpec[];
	top?: ReactNode;
	body?: ReactNode;
	footer?: ReactNode;
	/** Fixed top-right slot (the issue's actions menu). */
	action?: ReactNode;
	compact?: boolean;
	ghost?: boolean;
	/** The pill says the card waits on the person: an amber 1 px mark. */
	needsYou?: boolean;
	className?: string;
};

/** Shared hover, focus and selection wiring of every node, card or circle. */
export function useNodeInteraction(id: string) {
	const { selection, select, related, focus, setHoveredId, tabStopId } = useWorkflowMap();
	const selected = selection?.nodeId === id;
	// Hover wins over focus; a selected card is never dimmed.
	const hoverDimmed = related !== null && !related.has(id) && !selected;
	const focusDimmed = related === null && focus !== null && !focus.has(id) && !selected;
	return {
		selected,
		dimmed: hoverDimmed ? ("true" as const) : focusDimmed ? ("focus" as const) : undefined,
		open: () => select({ nodeId: id }),
		tabIndex: tabStopId === id ? 0 : -1,
		hoverProps: {
			onPointerEnter: () => setHoveredId(id),
			onPointerLeave: () => setHoveredId(null),
			onFocus: () => setHoveredId(id),
			onBlur: (event: React.FocusEvent<HTMLElement>) => {
				if (!event.currentTarget.contains(event.relatedTarget as Node | null)) setHoveredId(null);
			},
		},
	};
}

export function NodeHandles({ handles }: { handles: readonly HandleSpec[] }) {
	return (
		<>
			{handles.map((handle) => (
				<Handle
					className="wf-handle"
					data-tone={handle.tone === "return" ? "return" : undefined}
					id={handle.id}
					isConnectable={false}
					key={handle.id}
					position={handle.position}
					style={handle.style}
					type={handle.type}
				/>
			))}
		</>
	);
}

/**
 * The board's clean card: no border, 14px radius, status on top, title and facts in the
 * middle, who at the bottom. The card is a div with one stretched invisible button so
 * inner controls (chips, menu) are never nested inside a button.
 */
export function WorkflowNodeShell({ id, kind, label, handles, top, body, footer, action, compact, ghost, needsYou, className, describedBy }: NodeShellProps) {
	const { selected, dimmed, open, hoverProps, tabIndex } = useNodeInteraction(id);
	// React Flow measures a node's handles once. The return handles appear only when changes are
	// requested, so ask it to measure again whenever the set of handles changes.
	// The hook returns a new function on every render, so the effect reads the latest through a ref.
	const updateNodeInternals = useUpdateNodeInternals();
	const updateRef = useRef(updateNodeInternals);
	updateRef.current = updateNodeInternals;
	const handleKey = handles.map((handle) => `${handle.id}@${handle.style?.top ?? ""}`).join("|");
	useEffect(() => {
		updateRef.current(id);
	}, [handleKey, id]);
	const { rowHeights, reportHeight } = useWorkflowMap();
	const contentRef = useRef<HTMLDivElement>(null);
	const footerRef = useRef<HTMLDivElement>(null);
	// The content and footer layers keep their natural height inside a stretched card (the footer
	// only moves to the bottom): measuring them, and not the card, keeps the imposed row height out
	// of the next layout.
	useLayoutEffect(() => {
		const content = contentRef.current;
		if (!content || !reportHeight) return;
		// offsetTop is the card's padding, the same above and below.
		const measure = () => reportHeight(id, content.offsetTop * 2 + content.offsetHeight + (footerRef.current?.offsetHeight ?? 0));
		measure();
		if (typeof ResizeObserver === "undefined") return;
		const observer = new ResizeObserver(measure);
		observer.observe(content);
		if (footerRef.current) observer.observe(footerRef.current);
		return () => observer.disconnect();
	}, [id, reportHeight]);
	return (
		<div
			className={cn("wf-card wf-dim pointer-events-auto relative flex flex-col rounded-[14px] text-left", compact ? "p-3" : "p-3.5", className)}
			data-dimmed={dimmed}
			data-ghost={ghost ? "true" : undefined}
			data-needs-you={needsYou ? "true" : undefined}
			data-selected={selected ? "true" : undefined}
			data-workflow-node={id}
			style={{ width: NODE_WIDTH[kind], minHeight: rowHeights?.[id] }}
			{...hoverProps}
		>
			<button
				aria-describedby={describedBy}
				aria-label={label}
				aria-pressed={selected}
				className="absolute inset-0 z-0 cursor-pointer rounded-[14px] focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring"
				onClick={open}
				tabIndex={tabIndex}
				type="button"
			/>
			<NodeHandles handles={handles} />
			<div className={cn("pointer-events-none relative flex flex-col", compact ? "gap-2" : "gap-2.5")} ref={contentRef}>
				{top || action ? (
					<div className="flex items-center gap-2">
						{/* A cut pill takes the pointer, so its click has to open the card from here. */}
						<div className="flex min-w-0 flex-1 items-center gap-2" onClick={open}>
							{top}
						</div>
						{action ? <span className="pointer-events-auto relative z-10">{action}</span> : null}
					</div>
				) : null}
				{body ? <div className="flex flex-col gap-1">{body}</div> : null}
			</div>
			{footer ? (
				<div className={cn("pointer-events-none relative mt-auto flex items-center gap-2 text-xs text-muted-foreground", compact ? "pt-2" : "pt-2.5")} ref={footerRef}>
					{footer}
				</div>
			) : null}
		</div>
	);
}

/** A card title: optional mono number, then the text, clamped to two lines. */
export function CardTitle({ number, children, small }: { number?: number; children: ReactNode; small?: boolean }) {
	return (
		<div className={cn("line-clamp-2 overflow-hidden font-medium leading-[1.35] tracking-[-0.012em]", small ? "text-sm" : "text-[15px]")}>
			{number !== undefined ? <span className="font-mono text-xs font-normal text-muted-foreground">#{number} </span> : null}
			{children}
		</div>
	);
}

export function BranchRow({ children }: { children: ReactNode }) {
	return <div className="flex items-center gap-1.5 overflow-hidden font-mono text-xs text-muted-foreground">{children}</div>;
}

export function RefChips({ children }: { children: ReactNode }) {
	return <div className="flex flex-wrap gap-1.5">{children}</div>;
}

export function RefChip({ children }: { children: ReactNode }) {
	return <span className="whitespace-nowrap rounded-md bg-(--sb-chip) px-1.5 py-px text-xs">{children}</span>;
}

/** Letter avatar for people and the orchestrator, the board's 18px circle. */
export function LetterAvatar({ letter }: { letter: string }) {
	return (
		<span aria-hidden="true" className="grid size-[18px] flex-none place-items-center rounded-full bg-(--sb-chip) text-[10px] font-medium text-foreground">
			{letter}
		</span>
	);
}
