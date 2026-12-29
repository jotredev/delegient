import {
	Fragment,
	forwardRef,
	useState,
	type HTMLAttributes,
	type ReactNode,
} from "react";
import type { ExternalLinkComponent } from "./external-link";
import {
	CircleDotIcon,
	GitBranchIcon,
	GitPullRequestIcon,
	LoaderCircleIcon,
	MessageSquareIcon,
} from "./icons";
import {
	defaultProductUITranslator,
	getDisplayStatusLabel,
	getDisplayStatusPresentation,
	getKanbanColumnView,
	getSessionStatusView,
	sessionNeedsYou,
	toKanbanColumn,
	type KanbanColumnView,
	type ProductUITranslator,
	type StatusGlyph,
	type StatusTone,
} from "./session-presentation";
import type { KanbanColumn, SessionActivity, SessionStatus } from "./session-models";
import { branchTopic } from "./formatting";
import { UserAvatar } from "./UserAvatar";
import { cn } from "./utils";

export type BoardSessionPresentation = {
	activity?: SessionActivity;
	branch?: string;
	id: string;
	/**
	 * Daemon-derived lane placement. Absent only for fixtures and for a daemon
	 * too old to send one; {@link toKanbanColumn} then keeps the placement the
	 * session's status already implied.
	 */
	kanbanColumn?: KanbanColumn;
	/**
	 * Daemon-derived phrase for what is happening inside {@link kanbanColumn}
	 * ("Fixing CI failures", "Awaiting review"), replacing {@link status} as
	 * the card's status text. Translated via `getDisplayStatusLabel` for known
	 * phrases (see {@link DisplayStatus}); an unrecognized one -- a newer
	 * daemon that shipped a phrase before this build -- renders as the raw,
	 * already-renderable English text the API guarantees. The card styles the
	 * phrase with its daemon-owned Kanban column, so presentation never has to
	 * infer lifecycle semantics from human-readable copy. A daemon too old to
	 * send one falls back to the translated {@link status} label.
	 */
	displayStatus?: string;
	/**
	 * How a multi-PR session's live PRs stand when they do not all agree with
	 * the one {@link displayStatus} speaks for: `lead`, when several PRs share
	 * that state, replaces the phrase with its count ("2 awaiting review"), and
	 * `detail` follows it, muted ("1 waiting on #8277"). Absent for a single PR
	 * or when every live PR is in one state.
	 */
	prMix?: { lead?: string; detail: string };
	statusReadiness?: "checking" | "ready" | "unavailable";
	/**
	 * Daemon-confirmed termination fact. `status` can already read "merged"
	 * while the session is still live (the SCM merged before the session
	 * exited), so the finished-card PR progress footer requires this in
	 * addition to `status` before it renders.
	 */
	isTerminated?: boolean;
	provider: string;
	status: SessionStatus;
	statusPresentation?: BoardSessionStatusPresentation;
	/** Paint the plain card surface instead of the status's own tint, such as the terminated red. */
	plainSurface?: boolean;
	title: string;
	trackerIssue?: BoardTrackerIssue;
	updatedAt: string;
	lastUserMessageAt?: string;
};

export type BoardSessionStatusPresentation = {
	className: string;
	indicatorClassName: string;
	label: string;
	tone?: string;
	/** The pill's tone on the full card and the list; idle when unsaid. */
	statusTone?: StatusTone;
};

export type BoardPullRequestState = "closed" | "open" | "draft" | "merged";

export type BoardReviewerPresentation = {
	id: string;
	avatarUrl?: string;
};

export type BoardPullRequestPresentation = {
	commentCount?: number;
	number: number;
	reviewers?: BoardReviewerPresentation[];
	state: BoardPullRequestState;
	url: string;
};

export type BoardTrackerIssue = {
	number: number;
	repo: string;
	url: string;
	/** Stamped by tracker intake, rather than typed at spawn. */
	intake?: boolean;
};

export type BoardPullRequestProgress = Record<BoardPullRequestState, number> & {
	total: number;
};

export type BoardUsagePresentation = {
	accessibleLabel: string;
	compactLabel: string;
};

export type BoardPullRequestLabels = {
	more?: (count: number) => string;
	progress?: (progress: BoardPullRequestProgress) => string;
	short: string;
	showLess?: string;
	states: Record<BoardPullRequestState, string>;
};

export type BoardColumnLabels = {
	columnAria: (label: string) => string;
};

export type SessionsBoardGridViewProps<
	TSession extends BoardSessionPresentation = BoardSessionPresentation,
> = {
	columns: KanbanColumnView[];
	emptyColumnLabel?: string;
	labels: BoardColumnLabels;
	renderSessionCard: (session: TSession) => ReactNode;
	sessions: TSession[];
};

export function SessionsBoardGridView<TSession extends BoardSessionPresentation>({
	columns,
	emptyColumnLabel,
	labels,
	renderSessionCard,
	sessions,
}: SessionsBoardGridViewProps<TSession>) {
	const byColumn = new Map<KanbanColumn, TSession[]>();
	for (const session of sessions) {
		const column = toKanbanColumn(session.kanbanColumn, session.status);
		const sessionsForColumn = byColumn.get(column);
		if (sessionsForColumn) sessionsForColumn.push(session);
		else byColumn.set(column, [session]);
	}

	return (
		<div
			className="board-horizontal-scrollbar scrollbar-none h-full overflow-x-auto overflow-y-hidden"
			data-testid="board-horizontal-scroll"
		>
			<div
				className="relative grid h-full min-w-[64rem] grid-cols-4 gap-3 px-3 pb-3 pt-1 xl:min-w-0"
				data-board-grid=""
			>
				{columns.map((column) => (
					<BoardColumnView
						column={column}
						emptyColumnLabel={emptyColumnLabel}
						key={column.column}
						labels={labels}
						renderSessionCard={renderSessionCard}
						sessions={byColumn.get(column.column) ?? []}
					/>
				))}
			</div>
		</div>
	);
}

function BoardColumnView<TSession extends BoardSessionPresentation>({
	column,
	emptyColumnLabel,
	labels,
	renderSessionCard,
	sessions,
}: {
	column: KanbanColumnView;
	emptyColumnLabel?: string;
	labels: BoardColumnLabels;
	renderSessionCard: (session: TSession) => ReactNode;
	sessions: TSession[];
}) {
	const ordered = [...sessions].sort((left, right) => {
		const attentionPriority = Number(sessionNeedsYou(right)) - Number(sessionNeedsYou(left));
		return attentionPriority || right.updatedAt.localeCompare(left.updatedAt);
	});
	return (
		<section
			aria-label={labels.columnAria(column.label)}
			className="flex min-w-0 flex-col overflow-hidden rounded-[18px]"
			data-testid="board-column"
			data-column={column.column}
		>
			<div className="flex h-12 shrink-0 items-center gap-2.5 px-4 pt-1">
				<span
					data-testid="board-column-swatch"
					className="size-[var(--size-swatch)] rounded-full"
					style={{ backgroundColor: column.dot }}
				/>
				<span className={cn("text-sm font-medium tracking-tight", column.titleClassName)}>
					{column.label}
				</span>
				<span
					className="ml-auto inline-flex min-w-[24px] items-center justify-center rounded-full px-2 py-0.5 tabular-nums text-xs font-medium leading-none text-muted-foreground"
					data-board-column-count=""
				>
					{ordered.length}
				</span>
			</div>
			<div className="scrollbar-none min-h-0 flex-1 overflow-y-auto px-3 pb-3.5 pt-0.5">
				<div className="flex min-h-full flex-col gap-2.5">
					{ordered.length > 0 ? (
						ordered.map((session) => (
							<Fragment key={session.id}>{renderSessionCard(session)}</Fragment>
						))
					) : emptyColumnLabel ? (
						<div className="rounded-[14px] px-3.5 py-7 text-center text-xs text-passive" data-board-column-empty="">
							{emptyColumnLabel}
						</div>
					) : null}
				</div>
			</div>
		</section>
	);
}

export type SessionCardViewProps = {
	action?: ReactNode;
	/** The actions stay visible without hover, so they sit beside the time instead of over it. */
	actionPinned?: boolean;
	/** Full card only: who runs the session, mounted by the host; the avatar and name when absent. */
	agentFooter?: ReactNode;
	/** Full card only: the host's «next» line, under the chips. */
	nextStep?: ReactNode;
	/** Full card only: the people in a shared session. */
	people?: ReactNode;
	/** Full card only: the host's status pill; the card then writes the status detail itself. */
	renderStatusPill?: (status: ReturnType<typeof getBoardSessionStatusView>) => ReactNode;
	/** Short human name of the agent shown beside its avatar on full board cards. */
	agentName?: string;
	/** Latest session artifacts, shown as evidence below the PRs. */
	artifacts?: ReactNode;
	branchAction?: ReactNode;
	branchIcon?: ReactNode;
	branchLabel?: ReactNode;
	/** The dense layout for a grid of many cards (the archive): branch, PRs and
	 * time share one line, with no status footer strip. */
	compact?: boolean;
	error?: string;
	externalLink: ExternalLinkComponent;
	footer?: ReactNode;
	interactive?: boolean;
	labels: {
		formatTime: (timestamp: string) => string;
		intakeIssue: (id: string) => string;
		/** The label of an issue typed at spawn; falls back to intakeIssue. */
		issue?: (id: string) => string;
		pr: BoardPullRequestLabels;
		updatedAt: (timestamp: string) => string;
	};
	onOpen?: () => void;
	overlay?: ReactNode;
	prs?: BoardPullRequestPresentation[];
	renderAvatar: (provider: string) => ReactNode;
	/** A static rendering of the card (a hover preview): no attention pulse. */
	still?: boolean;
	renderUsage?: (usage: BoardUsagePresentation) => ReactNode;
	/** Live cost on the machine (memory, CPU while working), shown before
	 * token usage. Grey unless this card is part of the fix for a tight machine. */
	resource?: BoardUsagePresentation & { tone?: "neutral" | "warning" | "critical" };
	/** Set by a list that owns one selection (the archive): the card's fill
	 * follows it instead of its own hover and focus, so only one card is ever
	 * lit, and the card is not a focus target of its own. */
	selected?: boolean;
	session: BoardSessionPresentation;
	/** A short label above the title, such as whose session this is. */
	tag?: ReactNode;
	/** The task's type (Bug, Feature...): a chip on the full card, quiet text on the compact one; absent for an untyped task. */
	typeLabel?: string;
	translate?: ProductUITranslator;
	usage?: BoardUsagePresentation;
};

export function SessionCardView({
	action,
	actionPinned = false,
	agentFooter,
	nextStep,
	people,
	renderStatusPill,
	agentName,
	artifacts,
	branchAction,
	branchIcon,
	branchLabel,
	compact = false,
	error,
	externalLink,
	footer,
	interactive = true,
	labels,
	onOpen,
	overlay,
	prs = [],
	renderAvatar,
	renderUsage = (usage) => <SessionUsageMetricView usage={usage} />,
	resource,
	selected,
	session,
	tag,
	typeLabel,
	still = false,
	translate,
	usage,
}: SessionCardViewProps) {
	const badge = getSessionStatusView(session.status, translate);
	const status = getBoardSessionStatusView(session, translate);
	const branch = session.branch ?? "";
	const topic = branchTopic(branch);
	const showBranch = Boolean(branchLabel) || (branch !== "" && !sameLabel(topic, session.title) && !sameLabel(topic, session.id));
	// The SCM may already say merged while a session can still produce more PRs.
	const isFinishedForPullRequestProgress =
		session.status === "terminated" ||
		(session.status === "merged" && session.isTerminated === true);
	const pullRequestProgressLabel =
		prs.length > 0 && isFinishedForPullRequestProgress
			? labels.pr.progress?.(countBoardPullRequests(prs))
			: undefined;

	const listSelection = selected !== undefined;
	// The full card stays put under the pointer, as the map's does; only the archive's list reacts.
	const reacts = compact || listSelection;
	const statusLabel = <BoardSessionStatusLabel compact={compact} still={still} status={status} />;
	// The compact card reads the type after the state: no colour of its own.
	const typeText = typeLabel ? (
		<>
			<span aria-hidden="true" className="shrink-0 text-border-strong">·</span>
			<span className="min-w-0 shrink-0 truncate text-2xs text-muted-foreground" data-testid="session-task-type">{typeLabel}</span>
		</>
	) : null;
	const resourceMetric = resource ? (
		<SessionUsageMetricView
			className={cn(resource.tone === "critical" && "text-destructive", resource.tone === "warning" && "text-warning")}
			data-resource-tone={resource.tone ?? "neutral"}
			data-testid="session-resource"
			usage={resource}
		/>
	) : null;
	const dot = <span aria-hidden="true" className="text-border-strong">·</span>;
	const time = (
		<span className="tabular-nums text-muted-foreground" title={labels.updatedAt(session.updatedAt)}>
			{labels.formatTime(session.updatedAt)}
		</span>
	);
	const metrics = (
		<>
			{resourceMetric}
			{resource ? dot : null}
			{usage ? renderUsage(usage) : null}
			{usage ? dot : null}
			{time}
		</>
	);
	const [prsExpanded, setPrsExpanded] = useState(false);
	const limitedPrs = limitBoardPullRequests(prs);
	const hasOverflowPrs = limitedPrs.hiddenCount > 0;
	const visiblePrs = prsExpanded || !hasOverflowPrs ? prs : limitedPrs.visible;
	const prGroups = groupBoardPullRequests(visiblePrs).flatMap((group) => {
		const compactGroup = group.prs.filter((pr) => (pr.commentCount ?? 0) === 0);
		const commented = group.prs.filter((pr) => (pr.commentCount ?? 0) > 0);
		return [
			...(compactGroup.length > 0 ? [{ ...group, prs: compactGroup }] : []),
			...commented.map((pr) => ({ ...group, prs: [pr] })),
		];
	}).map((group) => (
		<BoardPullRequestGroup
			chips={!compact}
			externalLink={externalLink}
			group={group}
			key={`${group.state}-${group.prs.map((pr) => pr.url || pr.number).join("-")}`}
			labels={labels.pr}
		/>
	));
	const ExternalLink = externalLink;
	const issueLink = session.trackerIssue ? (
		<ExternalLink
			ariaLabel={(session.trackerIssue.intake ? labels.intakeIssue : (labels.issue ?? labels.intakeIssue))(`${session.trackerIssue.repo}#${session.trackerIssue.number}`)}
			className="inline-flex min-w-0 max-w-full items-center gap-x-1.5 self-start py-0.5 hover:underline"
			data-board-ref-chip="issue"
			href={session.trackerIssue.url}
			stopPropagation
		>
			<CircleDotIcon className="size-icon-2xs shrink-0" />
			<span className="truncate text-xs font-medium text-foreground">#{session.trackerIssue.number}</span>
		</ExternalLink>
	) : null;
	const prOverflowToggle = hasOverflowPrs ? (
		<button
			aria-expanded={prsExpanded}
			className="self-start rounded-sm py-0.5 text-2xs text-muted-foreground hover:text-foreground hover:underline"
			data-testid="session-pr-overflow-toggle"
			onClick={(event) => {
				event.stopPropagation();
				setPrsExpanded((current) => !current);
			}}
			type="button"
		>
			{prsExpanded
				? (labels.pr.showLess ?? "Show less")
				: (labels.pr.more ? labels.pr.more(limitedPrs.hiddenCount) : `+${limitedPrs.hiddenCount} more`)}
		</button>
	) : null;
	const branchRow = showBranch ? (
		<>
			{branchIcon ?? <GitBranchIcon aria-hidden="true" className="size-icon-2xs shrink-0" />}
			{branchLabel ?? <span className="truncate text-muted-foreground" title={branch}>{topic}</span>}
			{branchAction}
		</>
	) : null;

	return (
		<div
			onClick={interactive ? onOpen : undefined}
			data-telemetry-id={interactive ? "board.card" : undefined}
			role={interactive || still ? undefined : "listitem"}
			className={cn(
				still
					? // The enclosing hover card owns the preview surface.
						"relative w-full bg-transparent text-left"
					: listSelection || !compact
						? // No transition: a list draws its one selection instantly, and the full card never changes.
							"group relative w-full rounded-lg border border-border text-left"
						: "group relative w-full rounded-lg border border-border text-left transition-[background-color,box-shadow,transform] duration-[120ms] ease-out",
				!still && ((session.plainSurface ? undefined : badge.cardClassName) ?? "border-border bg-surface"),
				interactive &&
					(listSelection || !reacts
						? "cursor-pointer"
						: "cursor-pointer hover:bg-interactive-hover focus-within:bg-interactive-hover active:scale-[0.99] has-[button:active]:scale-100 has-[a:active]:scale-100"),
				status.needsAttention && !still &&
					"animate-attention-card-pulse border-status-needs-you bg-[color-mix(in_srgb,var(--color-status-needs-you)_8%,var(--color-surface))]",
				selected && "border-border-strong bg-interactive-hover",
				// A grid of compact cards lines each row up: every card fills it.
				compact && "h-full",
			)}
			data-selected={selected || undefined}
			data-testid="board-session-card"
			data-session-id={session.id}
		>
			{interactive && onOpen && !listSelection ? (
				<button
					aria-label={session.title}
					className={cn(
						"pointer-events-none absolute inset-0 outline-none",
						// The map card's focus outline, since the fill no longer says where focus is.
						!compact && "rounded-[14px] focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring",
					)}
					type="button"
				/>
			) : null}
			{compact ? (
				<div className="px-3 py-2">
					{tag ? (
						<div className="mb-1.5 flex min-w-0" data-testid="board-session-tag">
							{tag}
						</div>
					) : null}
					<div className="flex min-w-0 items-center gap-2.5">
						{renderAvatar(session.provider)}
						<div
							className="min-w-0 flex-1 line-clamp-2 overflow-hidden text-balance text-sm font-medium leading-tight tracking-tight text-foreground"
							title={session.title}
						>
							{session.title}
						</div>
						{overlay || action ? (
							<div className="relative z-10 -mr-1 shrink-0 self-center">
								{overlay}
								{action}
							</div>
						) : null}
					</div>
					{/* Every compact card has the same shape: branch and time on one
					    line, then the PRs on their own. */}
					<div className="mt-1 flex min-w-0 flex-col gap-1 text-2xs text-muted-foreground" data-testid="session-card-meta">
						{issueLink}
						<div className="flex min-h-5 min-w-0 items-center gap-2">
							<div className="flex min-w-0 flex-1 items-center gap-1.5 font-sans">{branchRow}</div>
							{/* A long status truncates rather than squeezing out the branch;
							    only the time and metrics keep their full width. */}
							<div className="flex min-w-0 max-w-[70%] items-center justify-end gap-2 whitespace-nowrap">
								{statusLabel}
								{typeText}
								<div className="flex shrink-0 items-center gap-2">{metrics}</div>
							</div>
						</div>
						{prGroups.length > 0 ? (
							<div className="flex min-w-0 flex-wrap items-center gap-x-2.5 gap-y-0.5">
								{prGroups}
								{prOverflowToggle}
							</div>
						) : null}
					</div>
					{pullRequestProgressLabel ? (
						<div
							className="mt-1 min-w-0 truncate text-2xs text-muted-foreground"
							data-testid="session-pr-progress"
							title={pullRequestProgressLabel}
						>
							{pullRequestProgressLabel}
						</div>
					) : null}
					{artifacts ? <div className="relative z-10 mt-1.5 min-w-0">{artifacts}</div> : null}
				</div>
			) : (
				<div className="flex min-w-0 flex-col gap-2.5 px-3.5 py-3.5" data-board-card-layout="">
					{/* The pill keeps its width; the time (and the hover actions over it) drops a line when it does not fit. */}
					<div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1" data-board-card-top="">
						{renderStatusPill ? renderStatusPill(status) : statusLabel}
						{/* One grid cell for time and actions, as wide as the wider of the two, so neither covers the pill. */}
						<div className={cn("ml-auto shrink-0 items-center whitespace-nowrap text-2xs text-muted-foreground", actionPinned ? "flex gap-1.5" : "grid justify-items-end")}>
							<span className={cn("col-start-1 row-start-1 inline-flex items-center gap-1.5", (overlay || action) && !actionPinned && "transition-opacity duration-150 group-hover:opacity-0 group-focus-within:opacity-0")}>
								{time}
							</span>
							{overlay || action ? (
								<div className="relative z-10 col-start-1 row-start-1 flex shrink-0 items-center gap-1">
									{overlay}
									{action}
								</div>
							) : null}
						</div>
					</div>

					<div className="flex min-w-0 flex-col gap-1" data-board-card-body="">
						{tag ? (
							<div className="mb-0.5 flex min-w-0" data-testid="board-session-tag">
								{tag}
							</div>
						) : null}
						<div
							className="min-w-0 line-clamp-2 overflow-hidden text-balance text-[15px] font-medium leading-snug tracking-[-0.012em] text-foreground"
							title={session.title}
						>
							{session.title}
						</div>
						{showBranch ? (
							<div className="flex min-w-0 items-center gap-1.5 font-mono text-2xs text-muted-foreground">
								{branchRow}
							</div>
						) : null}
					</div>

					{issueLink || prGroups.length > 0 || typeLabel || people ? (
						<div className="relative z-10 flex min-w-0 flex-wrap items-center gap-1.5 font-sans text-2xs text-muted-foreground" data-board-card-chips="">
							{issueLink}
							{prGroups}
							{prOverflowToggle}
							{typeLabel ? (
								<span className="inline-flex min-w-0 max-w-full items-center text-xs font-medium text-foreground" data-board-ref-chip="type" data-testid="session-task-type">
									<span className="truncate">{typeLabel}</span>
								</span>
							) : null}
							{people ? <span className="ml-auto inline-flex">{people}</span> : null}
						</div>
					) : null}

					{renderStatusPill && (status.detail || status.verification) ? (
						<div className="min-w-0 text-2xs leading-snug text-muted-foreground wrap-anywhere">
							{status.detail ? <div>{status.detail}</div> : null}
							{status.verification ? <div>{status.verification}</div> : null}
						</div>
					) : null}
					{pullRequestProgressLabel ? (
						<div
							className="min-w-0 truncate text-2xs text-muted-foreground"
							data-testid="session-pr-progress"
							title={pullRequestProgressLabel}
						>
							{pullRequestProgressLabel}
						</div>
					) : null}
					{nextStep}
					{status.stateView.tone === "working" && !still ? (
						<div aria-hidden="true" className="sb-mini-progress">
							<i />
						</div>
					) : null}
					{artifacts ? <div className="relative z-10 min-w-0">{artifacts}</div> : null}

					{/* Agent on the left, live cost on the right; the cost drops a line when both do not fit. */}
					<div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1.5 text-xs font-medium text-muted-foreground" data-board-card-footer="">
						<div className="flex max-w-full shrink-0 items-center gap-1.5">
							{agentFooter ?? (
								<>
									{renderAvatar(session.provider)}
									{agentName ? <span className="truncate">{agentName}</span> : null}
								</>
							)}
						</div>
						{resource || usage ? (
							<div className="ml-auto flex shrink-0 items-center gap-1.5 whitespace-nowrap font-normal">
								{resourceMetric}
								{resource && usage ? dot : null}
								{usage ? renderUsage(usage) : null}
							</div>
						) : null}
					</div>
				</div>
			)}
			{error ? (
				<div className="border-t border-border px-3.5 py-1.5 text-2xs text-destructive" role="alert">
					{error}
				</div>
			) : null}
			{footer}
		</div>
	);
}

const BOARD_TONE: Record<StatusTone, string> = {
	working: "blue",
	"needs-you": "coral",
	validating: "violet",
	"in-review": "amber",
	ready: "green",
	merged: "violet",
	failure: "coral",
	idle: "neutral",
};

const BOARD_TONE_CLASS: Record<StatusTone, string> = {
	working: "text-status-working",
	"needs-you": "text-status-needs-you",
	validating: "text-status-validating",
	"in-review": "text-status-in-review",
	ready: "text-success",
	merged: "text-status-merged",
	failure: "text-status-needs-you",
	idle: "text-muted-foreground",
};

export function getBoardSessionStatusView(
	session: BoardSessionPresentation,
	translate: ProductUITranslator = defaultProductUITranslator,
) {
	const needsAttention = sessionNeedsYou(session);
	const { displayStatus, status, statusPresentation, statusReadiness } = session;
	const column = getKanbanColumnView(toKanbanColumn(session.kanbanColumn, status), translate);
	const phrase = displayStatus
		?? (session.isTerminated ? (status === "merged" ? "Merged" : "Terminated")
			: session.activity?.state === "blocked" ? "Blocked"
				: session.activity?.state === "waiting_input" ? "Needs input"
					: undefined);
	const presentation = getDisplayStatusPresentation(phrase);
	const verification = statusReadiness === "checking" ? translate("session.statusChecking")
		: statusReadiness === "unavailable" ? translate("session.statusUnavailable") : undefined;

	// Recovery verifies the agent. Keep persisted requests for input and PR states
	// visible alongside it, while withholding unconfirmed runtime activity.
	const showKnownStatus = !statusPresentation && (
		needsAttention || session.isTerminated || status === "terminated"
		|| presentation?.tone === "ready" || presentation?.tone === "merged" || presentation?.tone === "failure"
		|| phrase === "Closed without merge" || phrase === "Terminated" || phrase === "Waiting on base PR"
	);
	const withheld = verification !== undefined && !showKnownStatus;
	// A daemon too old to send a phrase: the coarse status picks the tone.
	const legacyTone: StatusTone | undefined = presentation ? undefined
		: status === "mergeable" ? "ready"
			: status === "merged" ? "merged"
				: status === "ci_failed" || status === "changes_requested" ? "failure"
					: needsAttention ? "in-review"
						: undefined;
	const tone = presentation?.tone ?? legacyTone;
	// What the pill draws: the same tone and glyph the workflow map reads from the shared table.
	const stateView: { tone: StatusTone; glyph: StatusGlyph } = withheld
		? { tone: "idle", glyph: statusReadiness === "checking" ? "spinner" : "dot" }
		: statusPresentation
			? { tone: statusPresentation.statusTone ?? "idle", glyph: statusPresentation.statusTone === "working" ? "spinner" : statusPresentation.statusTone === "failure" ? "alert" : "dot" }
			: presentation
				? { tone: presentation.tone, glyph: presentation.glyph }
				: legacyTone
					? { tone: legacyTone, glyph: legacyTone === "ready" ? "pr" : legacyTone === "merged" ? "merge" : legacyTone === "failure" ? "alert" : "question" }
					: status === "working" ? { tone: "working", glyph: "spinner" } : { tone: "idle", glyph: "dot" };

	return {
		stateView,
		label: withheld
			? verification
			: (statusPresentation?.label ?? (!verification ? session.prMix?.lead : undefined)
				?? (phrase ? getDisplayStatusLabel(phrase, translate) : getSessionStatusView(status, translate).label)),
		detail: !verification && !statusPresentation ? session.prMix?.detail : undefined,
		verification: withheld ? undefined : verification,
		needsAttention,
		column: statusPresentation ? undefined : column.column,
		tone: withheld ? "neutral" : tone ? BOARD_TONE[tone] : { building: "blue", validating: "violet", needs_review: "amber", ready: "green", archive: "neutral" }[column.column],
		className: withheld ? "text-muted-foreground"
			: tone && !statusPresentation ? BOARD_TONE_CLASS[tone]
				: (statusPresentation?.className ?? column.titleClassName),
		spinning: withheld ? statusReadiness === "checking"
			: !verification && !needsAttention && (displayStatus
				? (getDisplayStatusPresentation(displayStatus)?.spinning ?? false)
				: status === "working" || status === "review_pending"),
	};
}

export function BoardSessionStatusLabel({ status, compact = false, still = false }: {
	status: ReturnType<typeof getBoardSessionStatusView>;
	compact?: boolean;
	still?: boolean;
}) {
	const { label, detail, verification, spinning } = status;
	const fullLabel = detail ? `${label} · ${detail}` : label;
	return (
		<span className="inline-flex min-w-0 max-w-full flex-col items-start gap-0.5">
			<span
				className={cn("inline-flex min-w-0 max-w-full items-center gap-1.5 text-2xs font-medium", status.className)}
				data-kanban-column={status.column}
				data-status-tone={status.tone}
				data-testid="session-status"
			>
				{spinning ? (
					<span aria-hidden="true" className="block size-icon-2xs shrink-0 animate-spin align-middle motion-reduce:animate-none"><LoaderCircleIcon className="size-full" /></span>
				) : !compact ? (
					<span
						aria-hidden="true"
						className="size-1.5 shrink-0 rounded-full bg-current"
						data-status-pulse={status.needsAttention && !still ? "" : undefined}
					/>
				) : null}
				<span className={compact ? "min-w-0 truncate" : "min-w-0 wrap-anywhere"} title={fullLabel}>
					{label}
					{detail ? <span className="text-muted-foreground"> · {detail}</span> : null}
				</span>
			</span>
			{verification ? (
				<span className={cn("max-w-full text-2xs leading-snug text-muted-foreground", compact ? "truncate" : "wrap-anywhere")} title={verification}>
					{verification}
				</span>
			) : null}
		</span>
	);
}

export const SessionUsageMetricView = forwardRef<
	HTMLSpanElement,
	{ usage: BoardUsagePresentation } & HTMLAttributes<HTMLSpanElement>
>(({ className, usage, ...props }, ref) => (
	<span
		{...props}
		className={cn(
			"inline-flex shrink-0 items-center gap-1 whitespace-nowrap font-sans text-2xs text-muted-foreground",
			className,
		)}
		ref={ref}
	>
		{/* aria-label on a generic span is not reliably exposed, so the full
		    label is real text placed off-screen and the compact form is hidden
		    from assistive technology rather than read out twice. */}
		<span className="sr-only">{usage.accessibleLabel}</span>
		<span aria-hidden="true">{usage.compactLabel}</span>
	</span>
));
SessionUsageMetricView.displayName = "SessionUsageMetricView";

type BoardPullRequestGroupModel = {
	prs: BoardPullRequestPresentation[];
	state: BoardPullRequestState;
};

function BoardPullRequestGroup({
	chips,
	externalLink: ExternalLink,
	group,
	labels,
}: {
	/** Full card: each PR is one neutral chip holding its number, comments and reviewers. */
	chips: boolean;
	externalLink: ExternalLinkComponent;
	group: BoardPullRequestGroupModel;
	labels: BoardPullRequestLabels;
}) {
	const statusLabel = labels.states[group.state];
	const linkClassName = "pr-link hover:underline";
	// A full card's chip has no padding of its own: its two links fill it, so no press
	// falls through to the card, and they wrap onto two lines rather than clip.
	const chipLinkClassName = "min-h-[22px] grow rounded-[7px] focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring";
	return (
		// Wraps so a session with several PRs of one state stays inside the card
		// instead of shrinking its gaps away and spilling past the edge.
		<div className={chips ? "contents" : "flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1"}>
			{group.prs.map((pr) => {
				const hasComments = (pr.commentCount ?? 0) > 0;
				const Wrapper = chips ? "span" : Fragment;
				const wrapperProps = chips
					? { className: "inline-flex min-w-0 max-w-full flex-wrap items-stretch", "data-board-ref-chip": `pr-${group.state}` }
					: {};
				return (
					<Wrapper key={pr.url || pr.number} {...wrapperProps}>
						<ExternalLink
							ariaLabel={`PR #${pr.number} ${statusLabel}`}
							className={cn(
								"inline-flex min-w-0 max-w-full items-center gap-x-1.5",
								chips ? cn(chipLinkClassName, "flex-wrap pl-[7px]", hasComments ? "pr-[3px]" : "pr-[7px]") : "shrink-0 py-0.5",
								linkClassName,
							)}
							data-board-ref-chip={chips ? undefined : `pr-${group.state}`}
							href={pr.url}
							stopPropagation
						>
			<PullRequestLifecycleIcon state={group.state} />
			{chips ? null : <span className="sr-only">{labels.short}</span>}
			<span className={cn(chips ? "whitespace-nowrap" : "truncate", "font-sans text-xs font-medium text-foreground")}>{chips ? `${labels.short} ` : ""}#{pr.number}</span>
			<span className="sr-only">{statusLabel}</span>
			{hasComments ? (
				<div className="-ml-0.5 flex shrink-0 items-center pl-1">
					{(pr.reviewers ?? [])
						.slice(0, 3)
						.map((reviewer, index) => (
							<UserAvatar
								className={cn("size-5 rounded-full border-2 border-surface object-cover ring-1 ring-border", index > 0 && "-ml-1.5")}
								imageUrl={reviewer.avatarUrl}
								key={`${reviewer.id}-${index}`}
								name={reviewer.id}
							/>
						))}
				</div>
			) : null}
						</ExternalLink>
						{hasComments ? (
							<ExternalLink
								ariaLabel={`${pr.commentCount} comments on PR #${pr.number}`}
								className={cn(chips ? cn(chipLinkClassName, "pl-[3px] pr-[7px]") : "ml-auto", "inline-flex shrink-0 items-center gap-1 text-xs tabular-nums text-muted-foreground", linkClassName)}
								href={pr.url}
								stopPropagation
							>
								<MessageSquareIcon aria-hidden="true" className="size-icon-2xs" />
								{pr.commentCount}
							</ExternalLink>
						) : null}
					</Wrapper>
				);
			})}
		</div>
	);
}

function PullRequestLifecycleIcon({ state }: { state: BoardPullRequestState }) {
	const className = cn("size-icon-sm shrink-0", lifecycleClassName(state));
	return <GitPullRequestIcon aria-hidden="true" className={className} />;
}

export const BOARD_MERGED_PR_LIMIT = 3;
export const BOARD_TOTAL_PR_LIMIT = 6;

export type LimitedBoardPullRequests<T extends { state: BoardPullRequestState }> = {
	hiddenCount: number;
	visible: T[];
};

/**
 * Caps how many pull requests a session card shows at once so long-lived
 * sessions with many merged or stacked PRs do not take over the card.
 * Actionable PRs (open, draft) keep priority; settled PRs (merged, closed)
 * are capped independently and keep their most recent entries.
 */
export function limitBoardPullRequests<T extends { state: BoardPullRequestState }>(
	prs: readonly T[],
	options: { mergedLimit?: number; totalLimit?: number } = {},
): LimitedBoardPullRequests<T> {
	const mergedLimit = Math.max(0, options.mergedLimit ?? BOARD_MERGED_PR_LIMIT);
	const totalLimit = Math.max(0, options.totalLimit ?? BOARD_TOTAL_PR_LIMIT);

	const open: T[] = [];
	const draft: T[] = [];
	const merged: T[] = [];
	const closed: T[] = [];
	for (const pr of prs) {
		switch (pr.state) {
			case "open":
				open.push(pr);
				break;
			case "draft":
				draft.push(pr);
				break;
			case "merged":
				merged.push(pr);
				break;
			case "closed":
				closed.push(pr);
				break;
		}
	}

	if (prs.length <= totalLimit && merged.length + closed.length <= mergedLimit) {
		return { hiddenCount: 0, visible: [...prs] };
	}

	let remaining = totalLimit;
	const visibleOpen = open.slice(0, remaining);
	remaining -= visibleOpen.length;

	const visibleDraft = draft.slice(0, remaining);
	remaining -= visibleDraft.length;

	let settledBudget = Math.min(mergedLimit, remaining);
	const mergedTake = Math.min(merged.length, settledBudget);
	const visibleMerged = mergedTake > 0 ? merged.slice(-mergedTake) : [];
	settledBudget -= visibleMerged.length;

	const closedTake = Math.min(closed.length, settledBudget);
	const visibleClosed = closedTake > 0 ? closed.slice(-closedTake) : [];

	const visible = [...visibleOpen, ...visibleDraft, ...visibleMerged, ...visibleClosed];
	return {
		hiddenCount: prs.length - visible.length,
		visible,
	};
}

export function groupBoardPullRequests(
	prs: BoardPullRequestPresentation[],
): BoardPullRequestGroupModel[] {
	const groups = new Map<BoardPullRequestState, BoardPullRequestGroupModel>();
	for (const pr of prs) {
		const group = groups.get(pr.state);
		if (group) group.prs.push(pr);
		else groups.set(pr.state, { state: pr.state, prs: [pr] });
	}
	return Array.from(groups.values());
}

function countBoardPullRequests(prs: BoardPullRequestPresentation[]): BoardPullRequestProgress {
	const progress: BoardPullRequestProgress = {
		closed: 0,
		draft: 0,
		merged: 0,
		open: 0,
		total: prs.length,
	};
	for (const pr of prs) progress[pr.state] += 1;
	return progress;
}

function lifecycleClassName(state: BoardPullRequestState): string {
	switch (state) {
		case "draft":
			return "text-passive";
		case "merged":
			return "text-status-merged";
		case "closed":
			return "text-error";
		case "open":
			return "text-success";
	}
}

function sameLabel(a: string, b: string): boolean {
	const normalize = (value: string) =>
		value
			.toLowerCase()
			.replace(/^(feat|fix|chore|refactor|session)\//, "")
			.replace(/[^a-z0-9]+/g, "");
	return normalize(a) === normalize(b);
}
