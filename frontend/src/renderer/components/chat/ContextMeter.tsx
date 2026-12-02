/**
 * How full the conversation is.
 *
 * This replaces a bare token total in the chat composer. A total on its own is a
 * number with no scale: it cannot answer the question a user actually has, which
 * is "when will this conversation stop working". That failure is otherwise
 * undiagnosable from the UI, which is what makes it worth a permanent readout
 * rather than an error message after the fact.
 *
 * State is encoded in form as well as in number: a fill that grows, and a colour
 * that shifts at thresholds. Reading the digits is then optional rather than
 * required, which matters for something glanced at rather than studied.
 */

import { useCallback, useRef, useState, type ReactElement, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { cn } from "../../lib/utils";
import { formatTokenCount } from "../../lib/format-token-count";
import { Button } from "../ui/button";
import { HoverCard, HoverCardContent, HoverCardTrigger, useHoverCardDismiss } from "../ui/hover-card";
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from "../ui/tooltip";
import type { ConversationUsage } from "../../types/conversation";

/**
 * Where the fill changes colour.
 *
 * Chosen for what a user can still do at each point rather than for round
 * numbers. Below 70% a long conversation is unremarkable. From 70% it is worth
 * knowing before starting a large task, since the remaining room is no longer
 * most of the window. From 90% the next turn is genuinely at risk, which is a
 * different message from "getting full" and gets the alarm colour.
 */
const CONTEXT_WARN = 0.7;
const CONTEXT_CRITICAL = 0.9;

type Severity = "normal" | "warn" | "critical";

function contextSeverity(fraction: number): Severity {
	if (fraction >= CONTEXT_CRITICAL) return "critical";
	if (fraction >= CONTEXT_WARN) return "warn";
	return "normal";
}

/**
 * At rest the ring is quiet (muted, as in Orca's composer) so it only draws the
 * eye once it matters: caution amber from 70%, the alarm red from 90%.
 */
const RING: Record<Severity, string> = {
	normal: "text-muted-foreground",
	warn: "text-status-in-review",
	critical: "text-status-exited",
};

/* -------------------------------------------------------------------------- */

/** Compacting from the meter: the action, and why it cannot run right now, if it cannot. */
type CompactControl = {
	onCompact: () => void | Promise<unknown>;
	blockedReason?: string;
};

/** Moving the chat to the same model with a larger window, such as Opus to Opus (1M context). */
export type ExpandContextControl = {
	/** The window it moves to, as people say it: "1M". */
	size: string;
	onExpand: () => void | Promise<unknown>;
};

/** What the card can do from the meter. */
type CardActions = { compact?: CompactControl; expand?: ExpandContextControl };

export function ContextMeter({
	usage,
	compactsAt,
	onCompact,
	compactBlockedReason,
	expandContext,
	className,
}: {
	usage?: ConversationUsage;
	/** The size at which the agent compacts on its own, such as Claude Code's "200k". */
	compactsAt?: string;
	/** Compacts the conversation now. Set, the readout opens a card with a button for it. */
	onCompact?: () => void | Promise<unknown>;
	/** Why compacting cannot run right now (a turn is running, one is already compacting). */
	compactBlockedReason?: string;
	/** Offered when the model has a larger-window variant the chat can move to. */
	expandContext?: ExpandContextControl;
	className?: string;
}) {
	if (usage === undefined || (usage.contextUsed <= 0 && usage.contextWindow <= 0)) return null;

	return (
		// Scoped provider, as IntakeFields does: this component is rendered in surfaces
		// that do not all sit under the route-level one, and a tooltip with no provider
		// throws rather than degrading.
		<TooltipProvider>
			<div className={cn("flex shrink-0 items-center gap-2", className)}>
				<ContextReadout
					usage={usage}
					compactsAt={compactsAt}
					actions={{ compact: onCompact ? { onCompact, blockedReason: compactBlockedReason } : undefined, expand: expandContext }}
				/>
			</div>
		</TooltipProvider>
	);
}

function ContextReadout({ usage, compactsAt, actions }: { usage: ConversationUsage; compactsAt?: string; actions: CardActions }) {
	const { t } = useTranslation();
	const compactsLine = compactsAt ? <p className="mt-2 opacity-70">{t("contextMeter.compactsAt", { size: compactsAt.toUpperCase() })}</p> : null;
	const { contextUsed, contextWindow } = usage;

	// Failed turns can report 0 used with a valid model limit. That draws as an
	// empty 0% ring until the next turn reports a real reading. Without a window
	// there is no fraction to draw, so only the used count is shown.
	if (contextWindow <= 0) {
		const compactUsed = formatTokenCount(contextUsed).replace(/ tok$/, "");
		return (
			<ReadoutCard
				actions={actions}
				trigger={
					<span
						role="img"
						aria-label={t("contextMeter.unknownAria", { used: contextUsed.toLocaleString() })}
						className="relative inline-flex size-7 shrink-0 items-center justify-center rounded-(--radius-control) text-muted-foreground hover:bg-(--list-row-hover) focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
						data-context-meter=""
						tabIndex={0}
					>
						<svg aria-hidden="true" className="size-4" viewBox="0 0 24 24">
							<circle cx="12" cy="12" fill="none" r="9" stroke="currentColor" strokeWidth="3" />
						</svg>
						<span aria-hidden="true" className="absolute text-micro">?</span>
					</span>
				}
			>
				<p className="font-medium">{t("contextMeter.unknownTitle", { used: compactUsed })}</p>
				<p>{t("contextMeter.unknownBody")}</p>
				{compactsLine}
			</ReadoutCard>
		);
	}

	// Clamped because a provider that reports slightly over its own window should
	// render as full rather than overflow the track.
	const fraction = Math.min(1, Math.max(0, contextUsed / contextWindow));
	const percent = Math.round(fraction * 100);
	const severity = contextSeverity(fraction);
	const exactUsage = `${contextUsed.toLocaleString()} / ${contextWindow.toLocaleString()}`;
	const compactUsage = `${formatTokenCount(contextUsed).replace(/ tok$/, "")} / ${formatTokenCount(contextWindow).replace(/ tok$/, "")}`;

	return (
		<ReadoutCard
			actions={actions}
			trigger={
				<div
					className={cn("inline-flex size-7 shrink-0 items-center justify-center rounded-(--radius-control) hover:bg-(--list-row-hover) focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring", RING[severity])}
					data-context-meter=""
					// A progressbar rather than a bare span: the fill is the primary
					// encoding, so a screen reader has to get the same value sighted
					// users get from its length.
					role="progressbar"
					tabIndex={0}
					aria-valuemin={0}
					aria-valuemax={100}
					aria-valuenow={percent}
					aria-label={t("contextMeter.ariaLabel")}
					aria-valuetext={t("contextMeter.valueText", { usage: exactUsage, percent })}
				>
					<svg aria-hidden="true" className="size-4 -rotate-90" viewBox="0 0 24 24">
						{/* The whole track in a faint tint of the fill, so a partial ring reads as a gauge, not a spinner. */}
						<circle cx="12" cy="12" fill="none" r="9" stroke="currentColor" strokeWidth="3" strokeOpacity="0.22" />
						<circle
							cx="12" cy="12" fill="none" r="9" stroke="currentColor" strokeWidth="3"
							strokeLinecap="round" pathLength="100"
							// A nearly-empty conversation keeps a visible sliver; a zero reading
							// stays an empty track so it does not look like measured usage.
							strokeDasharray={`${fraction > 0 ? Math.max(fraction * 100, 8) : 0} 100`}
							className="transition-[stroke-dasharray] duration-300"
						/>
					</svg>
				</div>
			}
		>
			{/* Orca's card: the title with the count beside it, then a bar in the ring's colour. */}
			<div className="flex items-baseline justify-between gap-6">
				<p className="text-sm font-medium">{t("contextMeter.title")}</p>
				<p className="tabular-nums opacity-70">{t("contextMeter.usage", { usage: compactUsage, percent })}</p>
			</div>
			<div aria-hidden="true" className={cn("mt-2 h-1.5 overflow-hidden rounded-full bg-current/15", RING[severity])}>
				<div className="h-full rounded-full bg-current" style={{ width: `${fraction > 0 ? Math.max(percent, 2) : 0}%` }} />
			</div>
			{compactsLine}
			{severity !== "normal" ? (
				<p className="mt-2">
					{severity === "critical" ? t("contextMeter.critical") : t("contextMeter.warn")}
				</p>
			) : null}
		</ReadoutCard>
	);
}

/**
 * The details on hover. A tooltip when there is nothing to do; a card when the conversation can be
 * compacted from here, since a tooltip cannot hold a button. The card opens on hover or focus, as
 * the tooltip does, and stays open while the pointer is on it.
 */
function ReadoutCard({ trigger, actions, children }: { trigger: ReactElement; actions: CardActions; children: ReactNode }) {
	// Controlled, so a key on the meter can open it without waiting out the hover delay.
	const [open, setOpen] = useState(false);
	if (!actions.compact && !actions.expand) {
		return (
			<Tooltip>
				<TooltipTrigger asChild>{trigger}</TooltipTrigger>
				<TooltipContent className={cn("w-64", READOUT_SURFACE)}>{children}</TooltipContent>
			</Tooltip>
		);
	}
	return (
		<HoverCard openDelay={150} open={open} onOpenChange={setOpen}>
			<ActionCard trigger={trigger} actions={actions} onShow={() => setOpen(true)}>
				{children}
			</ActionCard>
		</HoverCard>
	);
}

// A border separates it without the layered shadow's hover halos.
const READOUT_SURFACE = "border border-(--color-border-overlay) shadow-none";
const ENTER_CARD_KEYS = new Set(["Enter", " ", "ArrowDown"]);
/** The card's actions: full-width rows on the menu-row tone, so they read on the flyout in both themes. */
const CARD_ACTION_CLASS = "w-full justify-start bg-(--menu-row-hover) text-foreground hover:bg-(--menu-row-active)";

/**
 * Radix keeps a hover card's content out of the tab order, so the keyboard reaches the compact
 * button from the meter: Enter, Space or Down moves focus onto it, and Escape or Tab closes the
 * card back to the meter.
 */
function ActionCard({ trigger, actions, onShow, children }: { trigger: ReactElement; actions: CardActions; onShow: () => void; children: ReactNode }) {
	const close = useHoverCardDismiss();
	const triggerRef = useRef<HTMLElement | null>(null);
	const contentRef = useRef<HTMLDivElement>(null);
	const buttonRef = useRef<HTMLButtonElement | null>(null);
	// Set when a key asks for the button before the card shows: the button takes focus as it mounts.
	const focusOnMount = useRef(false);
	// Whether the keyboard brought focus into the card, so it goes back to the meter when the card closes.
	const enteredByKey = useRef(false);
	const setTrigger = useCallback((node: HTMLElement | null) => {
		triggerRef.current = node;
	}, []);
	const setButton = useCallback((node: HTMLButtonElement | null) => {
		buttonRef.current = node;
		if (!node || !focusOnMount.current) return;
		focusOnMount.current = false;
		node.focus();
	}, []);
	const leave = () => {
		close();
		if (enteredByKey.current) triggerRef.current?.focus();
		enteredByKey.current = false;
	};
	return (
		<>
			<HoverCardTrigger
				asChild
				ref={setTrigger}
				onKeyDown={(event) => {
					if (!ENTER_CARD_KEYS.has(event.key)) return;
					event.preventDefault();
					enteredByKey.current = true;
					if (buttonRef.current) return buttonRef.current.focus();
					focusOnMount.current = true;
					onShow();
				}}
				// Focus moving onto the card's button leaves the card open.
				onBlur={(event) => {
					if (event.relatedTarget instanceof Node && contentRef.current?.contains(event.relatedTarget)) event.preventDefault();
				}}
			>
				{trigger}
			</HoverCardTrigger>
			<HoverCardContent
				ref={contentRef}
				side="top"
				align="center"
				animation="enter"
				// A floating surface like the menus: flyout tone, the flyout shadow, no edge.
				className="w-72 max-w-none rounded-(--radius-group) border-0 bg-(--flyout) p-4 text-xs text-foreground shadow-(--shadow-flyout)"
				onEscapeKeyDown={(event) => {
					event.preventDefault();
					leave();
				}}
				onKeyDown={(event) => {
					if (event.key !== "Tab") return;
					event.preventDefault();
					leave();
				}}
			>
				{children}
				<div className="mt-3 flex flex-col gap-1.5">
					{/* The first button takes the keyboard focus that Enter, Space or Down sends into the card. */}
					{actions.compact ? <CompactButton {...actions.compact} buttonRef={setButton} onCompacted={leave} /> : null}
					{actions.expand ? <ExpandButton {...actions.expand} buttonRef={actions.compact ? undefined : setButton} onExpanded={leave} /> : null}
				</div>
			</HoverCardContent>
		</>
	);
}

function CompactButton({
	onCompact,
	blockedReason,
	buttonRef,
	onCompacted,
}: CompactControl & { buttonRef: (node: HTMLButtonElement | null) => void; onCompacted: () => void }) {
	const { t } = useTranslation();
	const [pending, setPending] = useState(false);
	const [failed, setFailed] = useState(false);
	return (
		<div className="flex flex-col items-stretch gap-1">
			<Button
				ref={buttonRef}
				size="sm"
				variant="ghost"
				className={CARD_ACTION_CLASS}
				disabled={Boolean(blockedReason) || pending}
				onClick={async () => {
					setPending(true);
					setFailed(false);
					try {
						await onCompact();
						onCompacted();
					} catch {
						setFailed(true);
					} finally {
						setPending(false);
					}
				}}
			>
				{pending ? t("contextMeter.compacting") : t("contextMeter.compactNow")}
			</Button>
			{blockedReason ? (
				<p className="text-muted-foreground">{blockedReason}</p>
			) : failed ? (
				<p role="alert" className="text-destructive">{t("contextMeter.compactFailed")}</p>
			) : null}
		</div>
	);
}

/** Moves the chat to the larger-window variant of its model; the next turn runs there. */
function ExpandButton({
	size,
	onExpand,
	buttonRef,
	onExpanded,
}: ExpandContextControl & { buttonRef?: (node: HTMLButtonElement | null) => void; onExpanded: () => void }) {
	const { t } = useTranslation();
	const [pending, setPending] = useState(false);
	const [failed, setFailed] = useState(false);
	return (
		<div className="flex flex-col items-stretch gap-1">
			<Button
				ref={buttonRef}
				size="sm"
				variant="ghost"
				className={CARD_ACTION_CLASS}
				disabled={pending}
				onClick={async () => {
					setPending(true);
					setFailed(false);
					try {
						await onExpand();
						onExpanded();
					} catch {
						setFailed(true);
					} finally {
						setPending(false);
					}
				}}
			>
				{t("contextMeter.expand", { size })}
			</Button>
			{failed ? <p role="alert" className="text-destructive">{t("contextMeter.expandFailed")}</p> : null}
		</div>
	);
}
