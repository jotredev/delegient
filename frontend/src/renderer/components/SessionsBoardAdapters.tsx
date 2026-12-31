import { useEffect, useId, useRef, useState, type MouseEvent, type ReactNode } from "react";
import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useNavigate, useRouter } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import {
	getBoardSessionStatusView,
	scmUserAvatarUrl,
	SessionCardView,
	type BoardPullRequestLabels,
	type BoardPullRequestProgress,
	type BoardSessionPresentation,
	type BoardColumnLabels,
	type BoardUsagePresentation,
	type ProductUITranslator,
} from "@aoagents/product-ui";
import { Archive, Check, Copy, File, GitBranch, LoaderCircle, RotateCcw, Share2, Trash2 } from "@/components/app-icons";
import type { MessageKey } from "../i18n";
import type { components } from "../../api/schema";
import { apiClient, apiErrorMessage } from "../lib/api-client";
import { apiErrorException } from "../lib/api-error-exception";
import { aoBridge } from "../lib/bridge";
import { clientForHost } from "../lib/host-clients";
import { commitSessionRename } from "../lib/commit-session-rename";
import { MAX_SESSION_DISPLAY_NAME_LEN } from "../hooks/useSessionRename";
import { useRemoteHostWorkspacesQuery, useWorkspaceQuery, workspaceQueryKeyForHost } from "../hooks/useWorkspaceQuery";
import { workerQueueQueryKey } from "../hooks/useWorkerQueue";
import { keptArtifactsQueryKey } from "../hooks/useKeptArtifacts";
import { useSettings } from "../hooks/useSettings";
import { prepareUnpublish, sessionDeleteTargets, sessionPublishedCheck, warnLinksStillLive } from "../lib/unpublish-artifacts";
import { useUiStore } from "../stores/ui-store";
import { sessionBranchPresentation } from "../lib/session-branch";
import { BranchNamingLabel } from "./BranchNamingLabel";
import { formatTimeCompact } from "../lib/format-time";
import { prBrowserUrl, sessionPRDisplaySummaries } from "../lib/pr-display";
import { sessionPRMix } from "../lib/session-pr-mix";
import { agentLabel } from "../lib/agent-options";
import { taskTypeLabel } from "../lib/task-type";
import type { SessionArtifact, WorkspaceSession } from "../types/workspace";
import type { WorkflowNode } from "../lib/workflow-graph";
import { isOrchestratorSession, sessionDeliverables, trackerIssueLink, workerSessions } from "../types/workspace";
import { formatCPU, formatMemory, type SessionMemoryReading } from "../hooks/useSessionMemory";
import type { ChipTone } from "@aoagents/product-ui";
import { useSessionScmSummary } from "../hooks/useSessionScmSummary";
import { useSessionIssueLink } from "../hooks/useSessionIssueLink";
import {
	clearTerminateSessionState,
	useTerminateSessionState,
} from "../hooks/useTerminateSession";
import { cn } from "../lib/utils";
import { appI18n } from "../i18n";
import { AgentAvatar } from "./AgentAvatar";
import { ProductExternalLink } from "./ProductExternalLink";
import { SessionArchiveDialog, type SessionArchiveChoice } from "./SessionArchiveDialog";
import { ConfirmDialog } from "./ConfirmDialog";
import { SessionContextMenuItems } from "./SessionContextMenuItems";
import { prefetchEditorHandoffState } from "../hooks/useEditorHandoff";
import { ContextMenu, ContextMenuContent, ContextMenuTrigger } from "./ui/context-menu";
import { Input } from "./ui/input";
import { Button } from "./ui/button";
import { Pressable } from "./ui/pressable";
import { ArtifactPreviewCard } from "./SessionLinkPreviewCard";
import { useHostShareLinks } from "./ShareArtifactPopover";
import { Checkbox } from "./ui/checkbox";
import { HoverCard, HoverCardTrigger } from "./ui/hover-card";
import { Tooltip, TooltipContent, TooltipTrigger } from "./ui/tooltip";
import { someoneElseWorking, type SessionPerson } from "../lib/session-people";
import { SessionPeopleStack } from "./SessionPeople";
import { SessionOwnerTag } from "./SessionOwnerTag";
import { MovedHereNote } from "./MovedHereNote";
import { MovedToCloudNote } from "./MovedToCloudNote";
import { useSessionContentExpired } from "../stores/content-expired-sessions-store";
import { workerNextStep } from "../lib/workflow-presentation";
import { WorkflowAgentLine } from "./workflow/WorkflowAgentFooter";
import { WorkflowNextStep } from "./workflow/WorkflowNextStep";
import { WorkflowStatusPill } from "./workflow/WorkflowStatusPill";
// The pill, the next line and their tones are the map's own, so are their styles.
import "./workflow/workflow-map.css";
import "./sessions-board.css";

export function toBoardSessionPresentation(
	session: WorkspaceSession,
	issue = trackerIssueLink(session.issueId),
): BoardSessionPresentation {
	const provisioningStatus =
		session.provisionState === "provisioning"
			? {
					className: "text-status-working",
					indicatorClassName: "bg-status-working animate-status-pulse",
					label: `Starting ${agentLabel(session.provider)}…`,
					tone: "var(--color-status-working)",
					statusTone: "working" as const,
				}
			: undefined;
	const failedStartStatus =
		session.provisionState === "failed"
			? {
					className: "text-status-exited",
					indicatorClassName: "bg-status-exited",
					label: "Start failed",
					tone: "var(--color-status-exited)",
					statusTone: "failure" as const,
				}
			: undefined;
	const importStatus = session.needsResume && !session.isTerminated
		? {
				className: "text-status-idle",
				indicatorClassName: "bg-status-idle",
				label: appI18n.t("session.importedNotOpened"),
				tone: "var(--color-status-idle)",
			}
		: undefined;
	return {
		activity: session.activity,
		branch: sessionBranchPresentation(session).branch,
		id: session.id,
		isTerminated: session.isTerminated,
		kanbanColumn: session.kanbanColumn,
		displayStatus: session.displayStatus,
		prMix: sessionPRMix(session),
		provider: session.provider,
		status: session.status,
		statusReadiness: session.statusReadiness,
		statusPresentation: provisioningStatus ?? failedStartStatus ?? importStatus,
		title: session.title,
		trackerIssue: issue,
		updatedAt: session.updatedAt,
		lastUserMessageAt: session.lastUserMessageAt,
	};
}

export function sessionsBoardLabels(t: TFunction): BoardColumnLabels {
	return {
		columnAria: (label) => t("shell.sessionsAria", { label }),
	};
}

export function BoardSessionCardAdapter({
	backgroundTasks,
	me,
	participants,
	memory,
	memoryTone,
	onOpen,
	onOpenArtifact,
	onOpenArtifacts,
	onShare,
	onTerminate,
	session,
}: {
	backgroundTasks?: ReactNode;
	/** Live reading of the session's process tree, for the card's resource chip. */
	memory?: SessionMemoryReading;
	/** Colour for the chip; neutral unless this card is part of the fix. */
	memoryTone?: ChipTone;
	onOpen: () => void;
	/** Opens the session with this artifact (by path) shown in the inspector. */
	onOpenArtifact?: (path: string) => void;
	onOpenArtifacts?: () => void;
	/** Opens the share dialog for this session; set only where this person can share it. */
	onShare?: () => void;
	onTerminate?: (choice: SessionArchiveChoice) => void;
	session: WorkspaceSession;
	/** The people in this session when it is shared. */
	participants?: readonly SessionPerson[];
	/** The signed-in cloud user, to tell their own work from someone else's. */
	me?: string;
}) {
	return (
		<DesktopSessionCard
			footer={backgroundTasks}
			me={me}
			participants={participants}
			memory={memory}
			memoryTone={memoryTone}
			onOpen={onOpen}
			onOpenArtifact={onOpenArtifact}
			onOpenArtifacts={onOpenArtifacts}
			onShare={onShare}
			onTerminate={onTerminate}
			session={session}
		/>
	);
}

/**
 * The map's status pill for a board session, on the card and in the list. `details` adds, under it,
 * what the card writes further down: the other PRs' summary and an unconfirmed status.
 */
export function BoardStatusPill({ status, details = false }: { status: ReturnType<typeof getBoardSessionStatusView>; details?: boolean }) {
	const pill = (
		<span
			className="inline-flex max-w-full shrink-0"
			data-board-pill=""
			data-kanban-column={status.column}
			data-status-tone={status.stateView.tone}
			data-testid="session-status"
		>
			<WorkflowStatusPill label={status.label} view={status.stateView} />
		</span>
	);
	if (!details || (!status.detail && !status.verification)) return pill;
	return (
		<span className="inline-flex min-w-0 max-w-full flex-col items-start gap-0.5">
			{pill}
			{[status.detail, status.verification].map((line) =>
				line ? <span className="max-w-full text-2xs leading-snug text-muted-foreground wrap-anywhere" key={line}>{line}</span> : null,
			)}
		</span>
	);
}

/**
 * The card's «next» line, by the map's rule for the same status. Only the daemon's own phrase says
 * it: nothing while the card shows a start, recovery or shared-work line instead. A loose task may
 * never open a PR, so «no PR yet» needs an issue.
 */
function boardNextStep(session: BoardSessionPresentation, hasPR: boolean, hasIssue: boolean) {
	if (!session.displayStatus || session.isTerminated || session.statusPresentation) return null;
	if (session.statusReadiness === "checking" || session.statusReadiness === "unavailable") return null;
	// The map's «waiting for review» would contradict these pills, which the board keeps.
	if (session.displayStatus === "Review failed" || session.displayStatus === "Review cancelled") return null;
	const next = workerNextStep(
		{
			state: "working",
			displayStatus: session.displayStatus as WorkflowNode["displayStatus"],
			activeAfterIntegration: false,
			pr: hasPR ? ({} as NonNullable<WorkflowNode["pr"]>) : null,
		},
		null,
	);
	return next?.key === "workflow.next.noPr" && !hasIssue ? null : next;
}

/** The board card for a session, rendered static for a sidebar hover preview. */
export function SessionPreviewCardAdapter({ session }: { session: WorkspaceSession }) {
	return <DesktopSessionCard interactive={false} session={session} still />;
}

export function ArchivedSessionCardAdapter({
	compact = false,
	hidePullRequestProgress = false,
	hideTerminatedStatus = false,
	isRestoreDisabled,
	onDelete,
	onOpen,
	isRestoring,
	restoreAction,
	restoreError,
	selected,
	session,
}: {
	/** The archive grid's dense card: branch, PRs and time on one line. */
	compact?: boolean;
	/** Drops the "1 of 1 PR merged" line; the PR links already say it. */
	hidePullRequestProgress?: boolean;
	hideTerminatedStatus?: boolean;
	isRestoreDisabled: boolean;
	/** Asks the host to confirm the delete, for a card inside a list that owns its keys. */
	onDelete?: () => void;
	/** Opens the session on click, making this a live board card (hover, menu). */
	onOpen?: () => void;
	isRestoring: boolean;
	restoreAction: (event: MouseEvent<HTMLButtonElement>) => void;
	restoreError?: string;
	/** The list's selection, which then replaces the card's own hover fill. */
	selected?: boolean;
	session: WorkspaceSession;
}) {
	const { t } = useTranslation();
	const branch = sessionBranchPresentation(session).branch ?? "";
	// The control plane refused its restore for data retention: say so instead of offering Restore.
	const contentExpired = useSessionContentExpired(session.cloud ? session.id : undefined);
	return (
		<DesktopSessionCard
			compact={compact}
			// A grid of many archived cards shows the PRs each session recorded
			// (and any summary already cached) instead of fetching and polling
			// one SCM summary per card.
			live={!compact}
			selected={selected}
			hidePullRequestProgress={hidePullRequestProgress}
			hideTerminatedStatus={hideTerminatedStatus}
			action={
				<div className="flex items-center">
					{/* A session that moved (to Delegient Cloud, or a Cloud one to another computer) continues there; the footer says where. */}
					{contentExpired || session.movedTo || session.cloud?.movedAway ? null : (
						<ArchiveRestoreButton
							isDisabled={isRestoreDisabled}
							isRestoring={isRestoring}
							label={t("shell.restoreNamed", { title: session.title })}
							onClick={restoreAction}
						/>
					)}
					{/* The control plane owns a cloud session's record; this daemon cannot delete it. */}
					{session.cloud ? null : <ArchiveDeleteButton isDisabled={isRestoreDisabled || isRestoring} onRequest={onDelete} session={session} />}
				</div>
			}
			branchAction={
				branch ? (
					<CopyActionButton
						copiedLabel={t("shell.copiedBranchNamed", { branch })}
						copyLabel={t("shell.copyBranchNamed", { branch })}
						value={branch}
					/>
				) : undefined
			}
			footer={
				<>
					{isOrchestratorSession(session) ? (
						<div className="border-t border-border px-2 py-1.5 text-2xs text-muted-foreground">{t("shell.orchestrator")}</div>
					) : null}
					{session.movedTo ? (
					<MovedToCloudNote session={session} className="border-t border-border px-2 py-1.5" />
					) : session.cloud?.movedAway ? (
					<MovedHereNote session={session} className="border-t border-border px-2 py-1.5" />
				) : (
					<ArchiveRestoreError message={contentExpired ? t("restoreUnavailable.contentExpired") : restoreError} />
				)}
				</>
			}
			interactive={Boolean(onOpen)}
			onOpen={onOpen}
			session={session}
		/>
	);
}

function DesktopSessionCard({
	me,
	participants,
	action,
	branchAction,
	compact = false,
	footer,
	hidePullRequestProgress = false,
	hideTerminatedStatus = false,
	interactive = true,
	live = true,
	memory,
	memoryTone,
	onOpen,
	onOpenArtifact,
	onOpenArtifacts,
	onShare,
	onTerminate,
	selected,
	session,
	still = false,
}: {
	action?: ReactNode;
	branchAction?: ReactNode;
	compact?: boolean;
	footer?: ReactNode;
	hidePullRequestProgress?: boolean;
	hideTerminatedStatus?: boolean;
	interactive?: boolean;
	/** Fetch and follow the session's PRs and archive state (on by default). */
	live?: boolean;
	memory?: SessionMemoryReading;
	memoryTone?: ChipTone;
	onOpen?: () => void;
	onOpenArtifact?: (path: string) => void;
	onOpenArtifacts?: () => void;
	onShare?: () => void;
	onTerminate?: (choice: SessionArchiveChoice) => void;
	selected?: boolean;
	session: WorkspaceSession;
	participants?: readonly SessionPerson[];
	me?: string;
	still?: boolean;
}) {
	const { t } = useTranslation();
	const queryClient = useQueryClient();
	const issue = useSessionIssueLink(session);
	const nextStepId = useId();
	const [confirmOpen, setConfirmOpen] = useState(false);
	const [renameOpen, setRenameOpen] = useState(false);
	const menuPrefetchTimer = useRef<ReturnType<typeof setTimeout>>(undefined);
	useEffect(() => () => clearTimeout(menuPrefetchTimer.current), []);
	const summaries = sessionPRDisplaySummaries(
		session,
		useSessionScmSummary(session.id, live, session.cloud?.orgId, session.cloud?.orgId ? session.autoInjectCI === true : false, session.hostId).data?.prs,
	);
	// Only the Archive button reads the board data; a static card has none.
	const termination = useTerminateSessionState(session.id, session.hostId, live && interactive);
	// Archiving is the owner workspace's; a guest's archive would always be refused.
	const showTerminate = interactive && session.isTerminated !== true && !session.cloud?.shared && onTerminate;
	const keepTerminateVisible = session.status === "merged";
	const resourcePresentation = toResourcePresentation(memory, session.activity?.state === "active", memoryTone, t);
	const translate: ProductUITranslator = (key, values) => t(key as MessageKey, values);

	const terminationOverlay = showTerminate ? (
		<SessionArchiveDialog
			onConfirm={(choice) => {
				setConfirmOpen(false);
				onTerminate(choice);
			}}
			onOpenChange={setConfirmOpen}
			open={confirmOpen}
			session={session}
			trigger={
				<Tooltip>
					<TooltipTrigger asChild>
						<span className="inline-flex">
							<Button
								aria-label={
									termination.isPending
										? t("shell.archivingNamedAria", { title: session.title })
										: t("shell.archiveNamed", { title: session.title })
								}
								className={cn(
									"rounded-sm",
									keepTerminateVisible || termination.isPending
										? "opacity-100 disabled:opacity-100"
										: "pointer-events-none opacity-0 group-hover:pointer-events-auto group-hover:opacity-100 group-focus-within:pointer-events-auto group-focus-within:opacity-100",
								)}
								onClick={(event) => {
									event.stopPropagation();
									clearTerminateSessionState(queryClient, session.id, session.hostId);
									// Always open the confirm; the modal owns its own dismissal.
									setConfirmOpen(true);
								}}
								disabled={termination.isPending}
								size="icon-sm"
								type="button"
								variant="quiet"
							>
								{termination.isPending ? (
									<LoaderCircle className="size-icon-sm animate-spin" aria-hidden="true" />
								) : (
									<Archive className="size-icon-sm" aria-hidden="true" />
								)}
							</Button>
						</span>
					</TooltipTrigger>
					<TooltipContent side="bottom">
						{termination.isPending ? t("shell.archivingSession") : t("shell.archiveSession")}
					</TooltipContent>
				</Tooltip>
			}
		/>
	) : undefined;

	// Share sits beside Archive and shows the same way: on hover or focus.
	const share = interactive && onShare ? onShare : undefined;
	const shareButton = share ? (
		<Tooltip>
			<TooltipTrigger asChild>
				<Button
					aria-label={t("share.titleNamed", { name: session.title })}
					className="rounded-sm pointer-events-none opacity-0 group-hover:pointer-events-auto group-hover:opacity-100 group-focus-within:pointer-events-auto group-focus-within:opacity-100"
					onClick={(event) => {
						event.stopPropagation();
						share();
					}}
					size="icon-sm"
					type="button"
					variant="quiet"
					data-board-share-session=""
				>
					<Share2 className="size-icon-sm" aria-hidden="true" />
				</Button>
			</TooltipTrigger>
			<TooltipContent side="bottom">{t("share.button")}</TooltipContent>
		</Tooltip>
	) : null;
	const people = participants && participants.length > 0 ? participants : undefined;

	const cardSession = hideTerminatedStatus
		? hideTerminatedCardStatus(toBoardSessionPresentation(session, issue))
		: withSharedWorkStatus(toBoardSessionPresentation(session, issue), participants, me, t);
	const next = boardNextStep(cardSession, summaries.length > 0, Boolean(session.issueId || issue));
	const peopleStack = people ? <SessionPeopleStack people={people} me={me} onActivate={share} /> : null;
	// The compact card keeps the circles beside its actions; the full one has its own place for them.
	const compactPeople = compact ? peopleStack : null;

	const card = (
		<SessionCardView
			action={action}
			actionPinned={Boolean(showTerminate) && (keepTerminateVisible || termination.isPending)}
			agentFooter={compact ? undefined : (
				<WorkflowAgentLine letter="W" role="" showModel={false} spec={{ agent: session.provider, model: "", effort: "" }} />
			)}
			nextStep={next ? <WorkflowNextStep id={nextStepId} onOpen={() => undefined} text={t(next.key, next.values)} tone={next.tone} /> : undefined}
			people={compact ? undefined : peopleStack}
			// An ended session in the archive hides its status altogether.
			renderStatusPill={(status) => (status.label ? <BoardStatusPill status={status} /> : null)}
			agentName={agentLabel(session.provider)}
			artifacts={
				interactive && onOpenArtifact ? (
					<BoardArtifactLinks artifacts={sessionDeliverables(session)} onOpen={onOpenArtifact} onOpenInspector={onOpenArtifacts} session={session} />
				) : undefined
			}
			branchAction={branchAction}
			branchLabel={sessionBranchPresentation(session).naming ? <BranchNamingLabel /> : undefined}
			branchIcon={<GitBranch aria-hidden="true" className="size-icon-2xs shrink-0" />}
			compact={compact}
			error={termination.error ?? undefined}
			externalLink={ProductExternalLink}
			footer={
				<>
					{footer}
				</>
			}
			interactive={interactive}
			labels={{
				formatTime: formatTimeCompact,
				intakeIssue: (id) => t("shell.intakeIssue", { id }),
				issue: (id) => t("shell.issueLink", { id }),
				pr: hidePullRequestProgress ? { ...pullRequestLabels(t), progress: undefined } : pullRequestLabels(t),
				updatedAt: (timestamp: string) =>
					t("shell.lastMessageAt", { time: formatTimeCompact(timestamp) }),
			}}
			onOpen={onOpen}
			resource={resourcePresentation}
			overlay={compactPeople || shareButton ? (
				<span className="inline-flex items-center gap-1">
					{/* The circles open the same share dialog, as they do in the session header. */}
					{compactPeople}
					{shareButton}
					{terminationOverlay}
				</span>
			) : terminationOverlay}
			prs={summaries.map((pr) => ({
				commentCount: pr.review.unresolvedBy.reduce((count, reviewer) => count + reviewer.count, 0),
				number: pr.number,
				reviewers: Array.from(
					new Map(
						pr.review.unresolvedBy.map((reviewer) => [reviewer.reviewerId, reviewer]),
					).values(),
				).map((reviewer) => ({
					avatarUrl: scmUserAvatarUrl(pr.provider, prBrowserUrl(pr), reviewer.reviewerId),
					id: reviewer.reviewerId,
				})),
				state: pr.state,
				url: prBrowserUrl(pr),
			}))}
			renderAvatar={(provider) => <AgentAvatar provider={provider} />}
			tag={session.cloud?.requestedBy ? <SessionOwnerTag session={session} /> : undefined}
			typeLabel={taskTypeLabel((key) => t(key), session.taskType)}
			session={cardSession}
			selected={selected}
			still={still}
			translate={translate}
		/>
	);
	if (!interactive) return card;
	return (
		<>
			<ContextMenu>
				<ContextMenuTrigger asChild>
					{/* The menu opens on its final rows: its data is read when the pointer
					    rests on the card, or at once on a press or focus. */}
					<div
						onFocusCapture={() => prefetchEditorHandoffState(queryClient, session)}
						onPointerDownCapture={() => prefetchEditorHandoffState(queryClient, session)}
						onPointerEnter={() => {
							clearTimeout(menuPrefetchTimer.current);
							menuPrefetchTimer.current = setTimeout(() => prefetchEditorHandoffState(queryClient, session), 100);
						}}
						onPointerLeave={() => clearTimeout(menuPrefetchTimer.current)}
					>
						{card}
					</div>
				</ContextMenuTrigger>
				<ContextMenuContent className="w-48">
					<SessionContextMenuItems
						changeType
						onArchive={showTerminate ? () => {
							clearTerminateSessionState(queryClient, session.id, session.hostId);
							setConfirmOpen(true);
						} : undefined}
						onRename={() => setRenameOpen(true)}
						session={session}
					/>
				</ContextMenuContent>
			</ContextMenu>
			<SessionRenameDialog onOpenChange={setRenameOpen} open={renameOpen} session={session} />
		</>
	);
}

/** A card has no title to edit in place, so the board renames through a small dialog. */
function SessionRenameDialog({
	onOpenChange,
	open,
	session,
}: {
	onOpenChange: (open: boolean) => void;
	open: boolean;
	session: WorkspaceSession;
}) {
	const { t } = useTranslation();
	const queryClient = useQueryClient();
	const inputRef = useRef<HTMLInputElement>(null);
	const [draft, setDraft] = useState(session.title);
	// Start each opening from the current title, but keep what is typed if the
	// title changes while the dialog is open.
	const [wasOpen, setWasOpen] = useState(open);
	if (open !== wasOpen) {
		setWasOpen(open);
		if (open) setDraft(session.title);
	}
	useEffect(() => {
		if (!open) return;
		// The confirm dialog focuses its button on open; the name field should win.
		const frame = requestAnimationFrame(() => inputRef.current?.select());
		return () => cancelAnimationFrame(frame);
	}, [open]);
	const name = draft.trim();
	// The card shows the new title as the dialog closes; a failure rolls it back
	// and says so in a toast.
	const save = () => {
		onOpenChange(false);
		void commitSessionRename(queryClient, session, name);
	};
	return (
		<ConfirmDialog
			confirmDisabled={!name}
			confirmLabel={t("shell.rename")}
			description={null}
			onConfirm={save}
			onOpenChange={onOpenChange}
			open={open}
			title={t("shell.renameSession", { title: session.title })}
		>
			<Input
				aria-label={t("shell.renameSession", { title: session.title })}
				maxLength={MAX_SESSION_DISPLAY_NAME_LEN}
				onChange={(event) => setDraft(event.target.value)}
				onKeyDown={(event) => {
					if (event.key !== "Enter" || event.nativeEvent.isComposing || !name) return;
					event.preventDefault();
					save();
				}}
				ref={inputRef}
				value={draft}
			/>
		</ConfirmDialog>
	);
}

const BOARD_ARTIFACT_LIMIT = 2;
const BOARD_ARTIFACT_EXPANDED_LIMIT = 10;
const BOARD_ARTIFACT_HOVER_DELAY = 300;

/** The session's most recently updated artifacts, newest first. */
export function latestSessionArtifacts(artifacts: SessionArtifact[], limit = BOARD_ARTIFACT_LIMIT): SessionArtifact[] {
	return [...artifacts]
		.sort(
			(a, b) =>
				(Date.parse(b.updatedAt) || 0) - (Date.parse(a.updatedAt) || 0) || a.path.localeCompare(b.path),
		)
		.slice(0, limit);
}

function BoardArtifactLinks({
	artifacts,
	onOpen,
	onOpenInspector,
	session,
}: {
	artifacts: SessionArtifact[];
	onOpen: (path: string) => void;
	onOpenInspector?: () => void;
	session: WorkspaceSession;
}) {
	const { t } = useTranslation();
	const [expanded, setExpanded] = useState(false);
	const [previewPath, setPreviewPath] = useState<string | null>(null);
	const suppressedPointer = useRef<{ x: number; y: number } | null>(null);
	const previewTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
	const listId = useId();
	const reduceMotion = useReducedMotion();
	const cancelPendingPreview = () => {
		if (previewTimer.current !== null) clearTimeout(previewTimer.current);
		previewTimer.current = null;
	};
	useEffect(() => () => {
		if (previewTimer.current !== null) clearTimeout(previewTimer.current);
	}, []);
	if (artifacts.length === 0) return null;
	const sorted = latestSessionArtifacts(artifacts, BOARD_ARTIFACT_EXPANDED_LIMIT);
	const latest = sorted.slice(0, expanded ? BOARD_ARTIFACT_EXPANDED_LIMIT : BOARD_ARTIFACT_LIMIT);
	return (
		<div
			className="flex min-w-0 flex-col gap-0.5 font-sans text-2xs"
			data-testid="board-session-artifacts"
			onPointerLeave={() => {
				cancelPendingPreview();
				suppressedPointer.current = null;
			}}
		>
			<div className="flex min-w-0 flex-col" id={listId}>
				<AnimatePresence initial={false}>
					{latest.map((artifact) => (
						<motion.div
							key={artifact.path}
							initial={{ height: 0, opacity: 0 }}
							animate={{ height: "auto", opacity: 1 }}
							exit={{ height: 0, opacity: 0 }}
							transition={{ duration: reduceMotion ? 0 : 0.18, ease: [0.22, 1, 0.36, 1] }}
							className="flex min-w-0 flex-col overflow-hidden"
						>
							<HoverCard
								openDelay={BOARD_ARTIFACT_HOVER_DELAY}
								open={previewPath === artifact.path}
								onOpenChange={(open) => {
									if (open && !suppressedPointer.current) setPreviewPath(artifact.path);
									else if (!open) setPreviewPath((current) => current === artifact.path ? null : current);
								}}
							>
								<HoverCardTrigger asChild>
									<Pressable
										aria-label={t("shell.openArtifactNamed", { name: artifact.name })}
										className="flex min-w-0 max-w-full items-center gap-1.5 self-start rounded-sm py-0.5 text-foreground hover:underline"
										onFocus={() => {
											cancelPendingPreview();
											suppressedPointer.current = null;
										}}
										onPointerLeave={cancelPendingPreview}
										onPointerMove={(event) => {
											const pointer = suppressedPointer.current;
											if (!pointer) return;
											cancelPendingPreview();
											if (Math.hypot(event.clientX - pointer.x, event.clientY - pointer.y) < 4) return;
											previewTimer.current = setTimeout(() => {
												previewTimer.current = null;
												suppressedPointer.current = null;
												setPreviewPath(artifact.path);
											}, BOARD_ARTIFACT_HOVER_DELAY);
										}}
										onClick={(event) => {
											event.stopPropagation();
											onOpen(artifact.path);
										}}
										type="button"
									>
										<File aria-hidden="true" className="size-icon-2xs shrink-0 text-muted-foreground" />
										<span className="truncate leading-none">{artifact.name}</span>
									</Pressable>
								</HoverCardTrigger>
								<ArtifactPreviewCard artifact={artifact} session={session} />
							</HoverCard>
						</motion.div>
					))}
				</AnimatePresence>
			</div>
			{artifacts.length > BOARD_ARTIFACT_LIMIT ? (
				<div className="flex flex-wrap items-center gap-x-3 gap-y-0.5">
					<Pressable
						aria-controls={listId}
						aria-expanded={expanded}
						className="self-start rounded-sm py-0.5 text-muted-foreground hover:text-foreground hover:underline"
						onClick={(event) => {
							event.stopPropagation();
							cancelPendingPreview();
							suppressedPointer.current = { x: event.clientX, y: event.clientY };
							setPreviewPath(null);
							setExpanded(!expanded);
						}}
						type="button"
					>
						{expanded ? t("shell.showLess") : t("shell.moreArtifacts", { count: artifacts.length - BOARD_ARTIFACT_LIMIT })}
					</Pressable>
					{expanded && artifacts.length > BOARD_ARTIFACT_EXPANDED_LIMIT && onOpenInspector ? (
						<Pressable
							className="rounded-sm py-0.5 text-muted-foreground hover:text-foreground hover:underline"
							onClick={(event) => {
								event.stopPropagation();
								onOpenInspector();
							}}
							type="button"
						>
							{t("shell.openArtifactsInInspector")}
						</Pressable>
					) : null}
				</div>
			) : null}
		</div>
	);
}

/**
 * While someone else in a shared session is writing to the agent, the card's
 * one status line says so, in the working color. A provisioning or failed
 * start keeps its own line.
 */
export function withSharedWorkStatus(
	session: BoardSessionPresentation,
	participants: readonly SessionPerson[] | undefined,
	me: string | undefined,
	t: TFunction,
): BoardSessionPresentation {
	const working = participants ? someoneElseWorking(participants, me) : undefined;
	if (!working || session.statusPresentation) return session;
	return {
		...session,
		statusPresentation: {
			className: "text-status-working",
			indicatorClassName: "bg-status-working",
			statusTone: "working",
			label: t("board.shared.working", { name: working.name || t("chat.shared.someone") }),
		},
	};
}

function hideTerminatedCardStatus(session: BoardSessionPresentation): BoardSessionPresentation {
	const terminated =
		session.displayStatus === "Terminated" ||
		(session.status === "terminated" && !session.displayStatus);
	if (!terminated) return session;
	return {
		...session,
		displayStatus: undefined,
		// No red tint either: the card reads like every other ended session.
		plainSurface: true,
		statusPresentation: {
			className: "hidden",
			indicatorClassName: "hidden",
			label: "",
			tone: "transparent",
		},
	};
}

function pullRequestLabels(t: TFunction): BoardPullRequestLabels {
	return {
		more: (count) => t("pr.checks.more", { count }),
		progress: (progress) => pullRequestProgressLabel(progress, t),
		short: t("pr.short"),
		showLess: t("shell.showLess"),
		states: {
			closed: t("pr.state.closed"),
			draft: t("pr.state.draft"),
			merged: t("pr.state.merged"),
			open: t("pr.state.open"),
		},
	};
}

function pullRequestProgressLabel(
	{ closed, draft, merged, open, total }: BoardPullRequestProgress,
	t: TFunction,
): string {
	return [
		t("pr.progress.merged", { count: total, merged }),
		open > 0 ? t("pr.progress.open", { count: open }) : undefined,
		draft > 0 ? t("pr.progress.draft", { count: draft }) : undefined,
		closed > 0 ? t("pr.progress.closed", { count: closed }) : undefined,
	]
		.filter((part): part is string => part !== undefined)
		.join(" · ");
}

/** "1.4 GB · 82%" while working, just "240 MB" while idle: an idle agent is
 * always at 0% and printing it is noise. */
function toResourcePresentation(
	memory: SessionMemoryReading | undefined,
	working: boolean,
	tone: ChipTone | undefined,
	t: TFunction,
): (BoardUsagePresentation & { tone?: ChipTone }) | undefined {
	if (!memory || memory.rssBytes <= 0) return undefined;
	const size = formatMemory(memory.rssBytes);
	if (!working) {
		return { accessibleLabel: t("shell.sessionMemoryAria", { size }), compactLabel: size, tone };
	}
	const cpu = formatCPU(memory.cpuPercent);
	return {
		accessibleLabel: t("shell.sessionResourceAria", { size, cpu }),
		compactLabel: `${size} · ${cpu}`,
		tone,
	};
}

/**
 * Permanently deletes an archived session. A worktree still on disk is cleaned
 * up first the way session cleanup does it, never forced: uncommitted work
 * refuses the delete, and the dialog says why.
 */
function ArchiveDeleteButton({
	isDisabled,
	onRequest,
	session,
}: {
	isDisabled: boolean;
	/** When set, the host shows the confirm instead of this button. */
	onRequest?: () => void;
	session: WorkspaceSession;
}) {
	const { t } = useTranslation();
	const [open, setOpen] = useState(false);
	return (
		<>
			<Tooltip>
				<TooltipTrigger asChild>
					<span className="inline-flex">
						<Button
							aria-label={t("shell.deleteSessionNamed", { title: session.title })}
							className="size-control-board-sm"
							size="none"
							variant="destructive-ghost"
							disabled={isDisabled}
							onClick={(event) => {
								event.stopPropagation();
								if (onRequest) onRequest();
								else setOpen(true);
							}}
							type="button"
						>
							<Trash2 className="size-icon-md" aria-hidden="true" />
						</Button>
					</span>
				</TooltipTrigger>
				<TooltipContent side="top">{t("shell.deleteSession")}</TooltipContent>
			</Tooltip>
			{onRequest ? null : <DeleteArchivedSessionDialog onOpenChange={setOpen} open={open} session={session} />}
		</>
	);
}

type DeletionItem = components["schemas"]["OrchestratorDeletionItem"];

const DELETION_CAUSES = {
	working: "deleteOrchestrator.cause.working",
	waiting: "deleteOrchestrator.cause.waiting",
	unmerged: "deleteOrchestrator.cause.unmerged",
	open_pr: "deleteOrchestrator.cause.openPr",
	dirty: "deleteOrchestrator.cause.dirty",
	queued: "deleteOrchestrator.cause.queued",
	unchecked: "deleteOrchestrator.cause.unchecked",
} as const satisfies Record<DeletionItem["cause"], MessageKey>;

type KeptBranch = components["schemas"]["OrchestratorKeptBranch"];

const KEPT_REASONS = {
	default: "deleteOrchestrator.branches.reason.default",
	protected: "deleteOrchestrator.branches.reason.protected",
	in_use: "deleteOrchestrator.branches.reason.in_use",
	other_pr: "deleteOrchestrator.branches.reason.other_pr",
	new_commits: "deleteOrchestrator.branches.reason.new_commits",
	checked_out: "deleteOrchestrator.branches.reason.checked_out",
	not_created: "deleteOrchestrator.branches.reason.not_created",
	unreachable: "deleteOrchestrator.branches.reason.unreachable",
	no_provider: "deleteOrchestrator.branches.reason.no_provider",
	refused: "deleteOrchestrator.branches.reason.refused",
	failed: "deleteOrchestrator.branches.reason.failed",
} as const satisfies Record<KeptBranch["reason"], MessageKey>;

/** Says which branches a deletion could not remove; it stays until dismissed. */
function warnKeptBranches(t: TFunction, kept: KeptBranch[]) {
	if (kept.length === 0) return;
	const lines = kept.map((item) => {
		const branch = [item.repo, item.branch].filter(Boolean).join("/");
		const reason = t(KEPT_REASONS[item.reason], { detail: item.detail ?? "" });
		return t(item.remote ? "deleteOrchestrator.branches.remote" : "deleteOrchestrator.branches.local", { branch, reason });
	});
	useUiStore.getState().showGlobalToast(t("deleteOrchestrator.branches.title", { count: kept.length }), lines.join("\n"), {
		tone: "error",
		durationMs: 0,
		dismissible: true,
	});
}

/**
 * The orchestrator that holds the chat of a replaced one, when that is why the
 * daemon refused to delete it.
 */
function successorOfReplaced(error: unknown): string | undefined {
	const { code, details } = (error ?? {}) as { code?: string; details?: { successorName?: string } };
	return code === "ORCHESTRATOR_REPLACED" ? details?.successorName : undefined;
}

/**
 * The one confirmation for deleting an orchestrator, running or archived, with
 * its workers. The daemon says what would be lost; what was shown is sent back,
 * so work that appeared since is asked about again.
 */
export function DeleteOrchestratorDialog({
	onDeleted,
	onOpenChange,
	open,
	session,
}: {
	onDeleted?: () => void;
	onOpenChange: (open: boolean) => void;
	open: boolean;
	session: WorkspaceSession;
}) {
	const { t } = useTranslation();
	const queryClient = useQueryClient();
	const navigate = useNavigate();
	const router = useRouter({ warn: false });
	const { hostId, workspaceId } = session;
	const local = useWorkspaceQuery({ enabled: open && !hostId, subscribed: open && !hostId });
	const remote = useRemoteHostWorkspacesQuery(hostId ?? "", { enabled: open && Boolean(hostId), subscribed: open && Boolean(hostId) });
	const sessions = (hostId ? remote.data : local.data)?.find((workspace) => workspace.id === workspaceId)?.sessions ?? [];
	const family = [session, ...workerSessions(sessions).filter((worker) => worker.orchestratorSessionId === session.id)];
	const artifacts = useFamilyArtifacts(family, open);
	const client = hostId ? clientForHost(hostId) : apiClient;
	const check = useQuery({
		queryKey: ["orchestrator-deletion", hostId ?? null, session.id],
		enabled: open,
		// Each opening asks again: an old answer must never be confirmed.
		gcTime: 0,
		retry: false,
		refetchOnWindowFocus: false,
		refetchOnReconnect: false,
		queryFn: async () => {
			const { data, error } = await client.GET("/api/v1/sessions/{sessionId}/deletion", { params: { path: { sessionId: session.id } } });
			if (error || !data) throw apiErrorException(error, t("deleteSession.failed"));
			return data;
		},
	});
	const [deleting, setDeleting] = useState(false);
	const [error, setError] = useState<string | null>(null);
	const [wasOpen, setWasOpen] = useState(open);
	if (open !== wasOpen) {
		setWasOpen(open);
		if (open) setError(null);
	}
	const data = check.isError ? undefined : check.data;
	// A refusal to check says it all: nothing is still being checked.
	const replacedBy = successorOfReplaced(check.error?.cause);
	const pending = data?.pending ?? [];
	const losing = pending.length > 0;
	const confirmDelete = async () => {
		setDeleting(true);
		setError(null);
		try {
			const links = await artifacts.prepareLinks();
			const { data: deleted, error: deleteError } = await client.POST("/api/v1/sessions/{sessionId}/deletion", {
				params: { path: { sessionId: session.id } },
				body: { acknowledged: pending.map((item) => item.key), ...(artifacts.keeping ? { keepArtifacts: true } : {}) },
			});
			if (deleteError) {
				const successor = successorOfReplaced(deleteError);
				if (successor) {
					setError(t("deleteOrchestrator.replaced", { name: successor }));
				} else if ((deleteError as { code?: string }).code === "ORCHESTRATOR_WORK_CHANGED") {
					setError(t("deleteOrchestrator.changed"));
					await check.refetch();
				} else {
					setError(t("deleteOrchestrator.failed", { reason: apiErrorMessage(deleteError, t("deleteSession.failed")) }));
				}
				return;
			}
			onOpenChange(false);
			onDeleted?.();
			warnKeptBranches(t, deleted?.keptBranches ?? []);
			if (router?.state.location.pathname.split("/").includes(session.id)) {
				void navigate(hostId
					? { to: "/host/$hostId/project/$projectId", params: { hostId, projectId: workspaceId } }
					: { to: "/projects/$projectId", params: { projectId: workspaceId } });
			}
			if (links) warnLinksStillLive(t, await links.unpublish());
		} catch (err) {
			setError(t("deleteOrchestrator.failed", { reason: err instanceof Error ? err.message : t("deleteSession.failed") }));
		} finally {
			setDeleting(false);
			// Also after a failure: the orchestrator may already be stopped.
			await Promise.all([
				queryClient.invalidateQueries({ queryKey: workspaceQueryKeyForHost(hostId) }),
				queryClient.invalidateQueries({ queryKey: workerQueueQueryKey(workspaceId, hostId) }),
				queryClient.invalidateQueries({ queryKey: keptArtifactsQueryKey }),
			]);
		}
	};
	const summary = { name: session.title, count: data?.workers ?? 0 };
	return (
		<ConfirmDialog
			busy={deleting}
			cancelLabel={losing ? t("deleteOrchestrator.wait") : undefined}
			// The alert's button is named by what it says.
			confirmAriaLabel={losing ? undefined : t("deleteOrchestrator.confirmAria")}
			confirmDisabled={!data || check.isFetching}
			confirmLabel={deleting ? t("deleteSession.deleting") : losing ? t("deleteOrchestrator.anyway") : t("deleteSession.confirm")}
			description={
				replacedBy
					? t("deleteOrchestrator.replaced", { name: replacedBy })
					: !data
					? t("deleteOrchestrator.checking")
					: losing ? t("deleteOrchestrator.lossBody", summary) : t("deleteOrchestrator.simple", summary)
			}
			destructive
			error={check.isError ? (replacedBy ? null : t("deleteOrchestrator.checkFailed", { reason: check.error.message })) : error}
			initialFocus="cancel"
			onConfirm={() => void confirmDelete()}
			onOpenChange={onOpenChange}
			open={open}
			title={losing ? t("deleteOrchestrator.lossTitle") : t("deleteOrchestrator.title", { name: session.title })}
		>
			{data ? (
				<div className="flex flex-col gap-3 text-control leading-5 text-foreground">
					{losing ? (
						<ul className="flex max-h-48 flex-col gap-1 overflow-y-auto">
							{pending.map((item) => (
								<li className="break-words" key={item.key}>
									{t(DELETION_CAUSES[item.cause], { name: item.sessionId === session.id ? session.title : item.name, detail: item.detail })}
								</li>
							))}
						</ul>
					) : null}
					<p>{t("deleteOrchestrator.histories")}</p>
					{data.keptHistories?.length ? (
						<div>
							<p>{t("deleteOrchestrator.kept")}</p>
							<ul className="max-h-24 overflow-y-auto text-settings-muted">
								{data.keptHistories.map((path) => <li className="break-all" key={path}>{path}</li>)}
							</ul>
						</div>
					) : null}
					{artifacts.field}
				</div>
			) : null}
		</ConfirmDialog>
	);
}

/**
 * The artifacts of an orchestrator and its workers: deleted with them unless the
 * box is checked, and then the links of the published ones stop working.
 */
function useFamilyArtifacts(family: WorkspaceSession[], open: boolean) {
	const { t } = useTranslation();
	const [keep, setKeep] = useState(false);
	const [wasOpen, setWasOpen] = useState(open);
	if (open !== wasOpen) {
		setWasOpen(open);
		if (open) setKeep(false);
	}
	const baseUrl = useSettings().settings?.cloudControlPlaneUrl ?? "";
	const hostLinks = useHostShareLinks();
	const publishedCount = family.reduce((sum, member) => sum + sessionPublishedCheck(member, hostLinks).known, 0);
	const count = family.reduce((sum, member) => sum + sessionDeliverables(member).length, 0);
	// A remote host's artifacts are deleted with their session.
	const keepable = !family[0].hostId;
	const keeping = keepable && keep;
	const checkboxId = useId();
	// Looked up while the files are there; unpublished only once they are gone.
	const prepareLinks = async () =>
		keeping
			? null
			: prepareUnpublish(baseUrl, (await Promise.all(family.map((member) => sessionDeleteTargets(baseUrl, member)))).flat(), {
					deleting: family.map((member) => ({ hostId: member.hostId, sessionId: member.id })),
				});
	const published = !keeping && publishedCount > 0 ? <p>{t("deleteSession.published", { count: publishedCount })}</p> : null;
	const field = (
		<>
			{keepable && count > 0 ? (
				<div className="flex items-start gap-2">
					<Checkbox className="mt-0.5" checked={keep} id={checkboxId} onCheckedChange={(next) => setKeep(next === true)} />
					<label className="min-w-0" htmlFor={checkboxId}>{t("deleteOrchestrator.keepArtifacts", { count })}</label>
				</div>
			) : null}
			{published}
		</>
	);
	return { field, keeping, prepareLinks };
}

/** The confirm behind every "delete permanently" on an archived session. */
export function DeleteArchivedSessionDialog(props: Parameters<typeof DeleteOrchestratorDialog>[0]) {
	return isOrchestratorSession(props.session) ? <DeleteOrchestratorDialog {...props} /> : <DeleteSessionDialog {...props} />;
}

/**
 * What a delete does with the session's artifacts: they are kept unless the box
 * is checked, and the links of the deleted ones are unpublished.
 */
function useArtifactChoice(session: WorkspaceSession, open: boolean) {
	const { t } = useTranslation();
	const [deleteArtifacts, setDeleteArtifacts] = useState(false);
	// Each opening starts keeping the artifacts.
	const [wasOpen, setWasOpen] = useState(open);
	if (open !== wasOpen) {
		setWasOpen(open);
		if (open) setDeleteArtifacts(false);
	}
	const baseUrl = useSettings().settings?.cloudControlPlaneUrl ?? "";
	// Only a local or remote host's session is deleted here: its files, matched
	// to this computer's host links on a remote host, say which are published.
	const publishedCount = sessionPublishedCheck(session, useHostShareLinks()).known;
	// This computer's session keeps its artifacts unless the box is checked;
	// they stay on the Artifacts page. A remote host's are deleted with it.
	const keepable = !session.hostId;
	const artifactCount = sessionDeliverables(session).length;
	const checkboxId = useId();
	// An empty or stale list is no proof the folder is empty; the daemon deletes
	// a session without files plainly.
	const keeping = keepable && !deleteArtifacts;
	// Looked up while the files are there; unpublished only once they are gone.
	const prepareLinks = async () =>
		keeping ? null : prepareUnpublish(baseUrl, await sessionDeleteTargets(baseUrl, session), { deleting: [{ hostId: session.hostId, sessionId: session.id }] });
	const field = keepable && artifactCount > 0 ? (
				<div className="flex items-start gap-2">
					<Checkbox
						id={checkboxId}
						className="mt-0.5"
						checked={deleteArtifacts}
						onCheckedChange={(next) => setDeleteArtifacts(next === true)}
					/>
					<div className="min-w-0 text-control leading-5">
						<label htmlFor={checkboxId} className="text-foreground">
							{t("deleteSession.deleteArtifacts", { count: artifactCount })}
						</label>
						<p className="text-settings-muted">
							{deleteArtifacts
								? publishedCount > 0 ? t("deleteSession.published", { count: publishedCount }) : t("deleteSession.deleteArtifactsHint", { count: artifactCount })
								: t("deleteSession.keepArtifactsHint", { count: artifactCount })}
						</p>
					</div>
				</div>
			) : publishedCount > 0 ? (
				<p className="text-control leading-5 text-foreground">{t("deleteSession.published", { count: publishedCount })}</p>
			) : null;
	return { field, keepable, keeping, prepareLinks };
}

function DeleteSessionDialog({
	onDeleted,
	onOpenChange,
	open,
	session,
}: {
	onDeleted?: () => void;
	onOpenChange: (open: boolean) => void;
	open: boolean;
	session: WorkspaceSession;
}) {
	const { t } = useTranslation();
	const queryClient = useQueryClient();
	const [deleting, setDeleting] = useState(false);
	const [error, setError] = useState<string | null>(null);
	// Each opening starts without the last attempt's error, keeping the artifacts.
	const [wasOpen, setWasOpen] = useState(open);
	if (open !== wasOpen) {
		setWasOpen(open);
		if (open) {
			setError(null);
		}
	}
	const released = session.workspaceCleanup === "removed" || session.workspaceCleanup === "not_applicable";
	const artifacts = useArtifactChoice(session, open);
	const confirmDelete = async () => {
		setDeleting(true);
		setError(null);
		try {
			const links = await artifacts.prepareLinks();
			const { error: deleteError } = await (session.hostId ? clientForHost(session.hostId) : apiClient).DELETE("/api/v1/sessions/{sessionId}", {
				params: { path: { sessionId: session.id }, query: { cleanup: true, ...(artifacts.keeping ? { keepArtifacts: true } : {}) } },
			});
			if (deleteError) {
				setError(apiErrorMessage(deleteError, t("deleteSession.failed")));
				return;
			}
			onOpenChange(false);
			onDeleted?.();
			if (links) warnLinksStillLive(t, await links.unpublish());
			await Promise.all([
				queryClient.invalidateQueries({ queryKey: workspaceQueryKeyForHost(session.hostId) }),
				...(artifacts.keepable ? [queryClient.invalidateQueries({ queryKey: keptArtifactsQueryKey })] : []),
			]);
		} catch (err) {
			setError(err instanceof Error ? err.message : t("deleteSession.failed"));
		} finally {
			setDeleting(false);
		}
	};
	const body = artifacts.keepable
		? released ? t("deleteSession.bodyKeep") : t("deleteSession.bodyKeepCleanup")
		: released ? t("deleteSession.body") : t("deleteSession.bodyCleanup");
	return (
		<ConfirmDialog
			busy={deleting}
			confirmAriaLabel={t("deleteSession.confirmAria")}
			confirmLabel={deleting ? t("deleteSession.deleting") : t("deleteSession.confirm")}
			description={body}
			destructive
			error={error}
			onConfirm={() => void confirmDelete()}
			onOpenChange={onOpenChange}
			open={open}
			title={t("deleteSession.dialog")}
		>
			{artifacts.field}
		</ConfirmDialog>
	);
}

function ArchiveRestoreButton({
	label,
	onClick,
	isRestoring,
	isDisabled,
}: {
	label: string;
	onClick: (event: MouseEvent<HTMLButtonElement>) => void;
	isRestoring: boolean;
	isDisabled: boolean;
}) {
	const { t } = useTranslation();
	return (
		<Tooltip>
			<TooltipTrigger asChild>
				<span className="inline-flex">
					<Button
						aria-label={label}
						className="size-control-board-sm"
						size="none"
						variant="quiet"
						disabled={isDisabled}
						onClick={onClick}
						type="button"
					>
						<RotateCcw className={cn("size-icon-md", isRestoring && "animate-spin")} aria-hidden="true" />
					</Button>
				</span>
			</TooltipTrigger>
			<TooltipContent side="top">
				{isRestoring ? t("shell.restoringSession") : t("shell.restoreSession")}
			</TooltipContent>
		</Tooltip>
	);
}

function ArchiveRestoreError({ message }: { message?: string }) {
	return message ? (
		<div className="border-t border-border px-2 py-1.5 text-2xs text-destructive" role="alert">
			{message}
		</div>
	) : null;
}

function CopyActionButton({
	copiedLabel,
	copyLabel,
	value,
}: {
	copiedLabel: string;
	copyLabel: string;
	value: string;
}) {
	const [copied, setCopied] = useState(false);
	const copiedTimeoutRef = useRef<ReturnType<typeof setTimeout> | null>(null);
	useEffect(
		() => () => {
			if (copiedTimeoutRef.current !== null) clearTimeout(copiedTimeoutRef.current);
		},
		[],
	);
	const buttonLabel = copied ? copiedLabel : copyLabel;
	const copyValue = async (event: MouseEvent<HTMLButtonElement>) => {
		event.stopPropagation();
		try {
			await aoBridge.clipboard.writeText(value);
		} catch {
			return;
		}
		setCopied(true);
		if (copiedTimeoutRef.current !== null) clearTimeout(copiedTimeoutRef.current);
		copiedTimeoutRef.current = setTimeout(() => {
			setCopied(false);
			copiedTimeoutRef.current = null;
		}, 1_500);
	};
	return (
		<Tooltip>
			<TooltipTrigger asChild>
				<Button
					aria-label={buttonLabel}
					className="size-4 rounded-sm"
					size="none"
					variant="quiet"
					onClick={(event) => void copyValue(event)}
					type="button"
				>
					{copied ? (
						<Check className="size-icon-2xs text-success" aria-hidden="true" />
					) : (
						<Copy className="size-icon-2xs" aria-hidden="true" />
					)}
				</Button>
			</TooltipTrigger>
			<TooltipContent side="bottom">{buttonLabel}</TooltipContent>
		</Tooltip>
	);
}
