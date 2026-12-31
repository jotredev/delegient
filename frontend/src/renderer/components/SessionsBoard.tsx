import { useTelemetrySurface } from "../lib/ui-usage-telemetry";
import { OrchestratorStartingChat } from "./chat/OrchestratorStartingChat";
import { useCallback, useDeferredValue, useEffect, useMemo, useRef, useState } from "react";
import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import gsap from "gsap";
import { useTranslation } from "react-i18next";
import type { MessageKey } from "../i18n";
import { useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import {
	SessionsBoardGridView,
	chipTone,
	getBoardSessionStatusView,
	largestSession,
	sessionNeedsYou,
	toKanbanColumn,
	type ChipTone,
} from "@aoagents/product-ui";
import { AlertTriangle, Archive, RotateCw } from "@/components/app-icons";
import {
	CLOUD_PROJECT_KIND,
	isScratchpadWorkspace,
	STANDALONE_WORKSPACE_ID,
	type WorkspaceSession,
	isOrchestratorSession,
	liveOrchestrators,
	newestActiveOrchestrator,
	orchestratorHealth,
	workerSessions,
} from "../types/workspace";
import { archivedProjectSessions, isArchivedSession } from "../lib/standalone-archive";
import { boardSearchTokens, filterBoardSessions } from "../lib/board-search";
import { boardOwnerResolver, boardScopeSessions, hasOwnBoard } from "../lib/board-scope";
import {
	boardKanbanColumnOrder,
	getKanbanColumnView,
	type KanbanColumnView,
} from "../lib/session-presentation";
import { useSessionMenuAvailable } from "../hooks/useAppMenuCommand";
import { isSettingsPageOpen, useAppShortcut, useSessionShortcut } from "../hooks/useAppShortcut";
import { useTerminateSession } from "../hooks/useTerminateSession";
import { useCloudCp } from "../hooks/useCloudCp";
import { useSessionParticipants } from "../hooks/useSessionParticipants";
import { useCloudProjectsQuery, useRemoteProjectQuery, useWorkspaceQuery, workspaceQueryKeyForHost } from "../hooks/useWorkspaceQuery";
import { useCloudOffering } from "../hooks/useCloudOffering";
import { FREESTYLE_PROVIDER, projectSandboxProvider, SHARE_FEATURE } from "../lib/cloud-offering";
import { useTeamsEnabled } from "../hooks/useTeamsEnabled";
import { ShareSessionDialog } from "./ShareSessionDialog";
import { BoardWelcome, ProjectBoardEmpty } from "./BoardEmptyStates";
import { ProjectImportOffer } from "./ProjectImportOffer";
import { PageTopbar, PageTopbarTitle } from "./PageTopbar";
import { ProjectTerminalPanel, ProjectTerminalTabs } from "./ProjectTerminals";
import { useProjectTerminals } from "../hooks/useProjectTerminals";
import { ToolbarSearch } from "./PageToolbar";
import { restartProjectOrchestrator } from "../lib/restart-orchestrator";
import { usesPreviewWorkspaceData } from "../lib/preview-mode";
import { demoBoardSessions } from "../lib/demo-board-sessions";
import { useUiStore } from "../stores/ui-store";
import { LocalStartupCurtain } from "./StartupCurtain";
import { useBoardPresentation } from "../hooks/useBoardPresentation";
import { useProjectOrchestratorAction } from "../hooks/useProjectOrchestratorAction";
import { openRemoteOrchestrator } from "../lib/remote-orchestrator";
import { labelForHost } from "../lib/host-clients";
import { HostOfflineStatus, hostOfflineReasonKey } from "./HostOfflineStatus";
import { cn } from "../lib/utils";
import { useConnectedHosts } from "../hooks/useHostConnection";
import { LOCAL_HOST, refKey, sessionUiKey } from "../lib/hosts";
import { useShellMaybe } from "../lib/shell-context";
import { sessionNavigateTarget } from "../lib/navigate-to-session";
import { ProjectTerminationFeedback } from "./SessionTopbarActions";
import { ProjectBoardActions } from "./ProjectBoardActions";
import { useDiagnosticsEnabled, usePressureState, useSessionMemory } from "../hooks/useSessionMemory";
import { AppMemoryIndicator, toSessionFacts } from "./SessionMemoryPanel";
import { Button } from "./ui/button";
import { Segmented, SegmentedItem } from "./ui/segmented";
import { SettingsOptionMenu } from "./settings/SettingsOptionMenu";
import { TASK_TYPES, type TaskType } from "../lib/task-type";
import { AgentAvatar } from "./AgentAvatar";
import { agentLabel } from "../lib/agent-options";
import { formatTimeCompact } from "../lib/format-time";
import { sessionBranchPresentation } from "../lib/session-branch";
import { recordManualWorkerOpen } from "../lib/session-management-telemetry";
import { useRemoveQueuedSpawn, useWorkerQueue } from "../hooks/useWorkerQueue";
import { WaitingTasks } from "./board/WaitingTasks";
import {
	BoardSessionCardAdapter,
	BoardStatusPill,
	sessionsBoardLabels,
	toBoardSessionPresentation,
} from "./SessionsBoardAdapters";

/** Focus here keeps Cmd/Ctrl+F for itself (its own find, or plain text editing). */
const BOARD_FIND_YIELDS_TO = "[role='dialog'], input, textarea, [contenteditable='true'], [role='textbox'], .xterm, .terminal-surface, .monaco-editor, .cm-editor, iframe, webview, [data-chat-find-scope], [data-chat-find-surface]";

type SessionsBoardProps = {
	/** When set, the board shows only this project's sessions. */
	projectId?: string;
	hostId?: string;
	/**
	 * The Board tab of this orchestrator: only its workers and waiting tasks,
	 * without the project page's own chrome. Unset is the project's board,
	 * which shows what no orchestrator holds.
	 */
	orchestratorId?: string;
};

export function SessionsBoard({ projectId, hostId, orchestratorId }: SessionsBoardProps) {
	const embedded = orchestratorId !== undefined;
	const { t } = useTranslation();
	const navigate = useNavigate();
	const queryClient = useQueryClient();
	const shell = useShellMaybe();
	const connected = useConnectedHosts().includes(hostId ?? "");
	const hostOffline = Boolean(hostId) && !connected;
	const savedHost = hostId ? shell?.remoteHosts?.find((host) => host.hostId === hostId) : undefined;
	const hostLabel = hostId ? labelForHost(hostId) ?? savedHost?.label ?? hostId : undefined;
	const scopeKey = `${refKey({ host: hostId ?? LOCAL_HOST, id: projectId ?? "all" })}${embedded ? `:${orchestratorId}` : ""}`;
	// Lanes follow the daemon's delivery order: building -> validating ->
	// in review -> ready. The middle two are one review-feedback loop, split by
	// whose turn it is.
	const columns: KanbanColumnView[] = boardKanbanColumnOrder.map((column) => getKanbanColumnView(column, t));
	const localWorkspaceQuery = useWorkspaceQuery();
	const remoteProjectQuery = useRemoteProjectQuery(hostId ?? "", projectId ?? "");
	const all = localWorkspaceQuery.data ?? [];
	const workspaces = hostId
		? remoteProjectQuery.data ? [remoteProjectQuery.data] : []
		: projectId ? all.filter((candidate) => candidate.id === projectId) : all;
	const workspace = projectId ? workspaces[0] : undefined;
	// A Freestyle cloud project's orchestrator starts in place (see
	// OrchestratorStartingChat); its session does not exist yet, so the
	// project's provider decides, as the control plane's does.
	// Only this machine's cloud projects start in place: a remote host's board
	// never reads this machine's cloud settings (as useCloudCp below).
	const localCloudBoard = !hostId && workspace?.kind === CLOUD_PROJECT_KIND;
	const cloudProjects = useCloudProjectsQuery({ enabled: localCloudBoard });
	// A cloud project's workers run in the control plane, which has no worker queue.
	const workerQueue = useWorkerQueue(projectId && !localCloudBoard ? projectId : undefined, hostId);
	const removeQueued = useRemoveQueuedSpawn(projectId, hostId);
	const workerLimit = workerQueue.data?.limit ?? null;
	const offering = useCloudOffering(localCloudBoard);
	const cloudProject = cloudProjects.data?.find((candidate) => candidate.id === projectId);
	const startsInPlace = localCloudBoard && cloudProject !== undefined &&
		projectSandboxProvider(cloudProject.config, offering) === FREESTYLE_PROVIDER;
	// Board chrome stays route-oriented; project context remains in the sidebar.
	const boardLabel = t("shell.board");
	const terminals = useProjectTerminals(projectId, hostId);
	const activeTerminal = embedded ? undefined : terminals.active;
	const allSessions = workspaces.flatMap((workspace) => workspace.sessions);
	const scopedSessions = workspaces.flatMap((workspace) => boardScopeSessions(workspace.sessions, orchestratorId));
	const ownerOf = boardOwnerResolver(allSessions);
	const waitingEntries = (workerQueue.data?.entries ?? []).filter((entry) => ownerOf(entry.requestedBy) === orchestratorId);
	// The queue counts places for the whole project, so its "of limit" only
	// matches a board that is the whole project: no orchestrator has its own.
	const wholeProject = !embedded && !allSessions.some(hasOwnBoard);
	const listsOnBoard = (session: WorkspaceSession) => !session.needsResume || isArchivedSession(session);
	const liveSessions = workerSessions(scopedSessions).filter(listsOnBoard);
	// The empty state says the project has no workers, so it asks the whole
	// project: a board whose workers all belong to orchestrators is empty lanes.
	const projectHasWorkers = workerSessions(allSessions).some(listsOnBoard);
	const demoWorkspaceId = projectId ?? workspaces[0]?.id;
	const sessions = !embedded && !hostId && usesPreviewWorkspaceData && demoWorkspaceId && liveSessions.length === 0
		? demoBoardSessions(demoWorkspaceId)
		: liveSessions;
	const orchestrator = projectId ? newestActiveOrchestrator(workspaces[0]?.sessions ?? []) : undefined;
	const projectActions = useProjectOrchestratorAction({
		projectId,
		project: workspace,
		orchestrator,
		orchestrators: projectId ? liveOrchestrators(workspaces[0]?.sessions ?? []) : undefined,
		source: "board",
		hostId,
	});
	const { isProjectRestarting, isProvisioning } = projectActions;
	// A Freestyle cloud project just created starts its orchestrator on its own
	// (only those are flagged, see CreateProjectFlow), so it opens on the
	// orchestrator starting in place rather than on an empty board.
	const autoStartFlagged = useUiStore((state) => !hostId && projectId !== undefined && state.autoStartOrchestratorProjectIds.has(projectId));
	const autoStartPending = autoStartFlagged && !orchestrator;
	const { openOrchestrator } = projectActions;
	useEffect(() => {
		if (embedded || !autoStartFlagged || !projectId) return;
		if (orchestrator) {
			useUiStore.getState().setAutoStartOrchestrator(projectId, false);
			return;
		}
		if (workspace?.kind !== CLOUD_PROJECT_KIND || !startsInPlace) return;
		// Read the store, not this render: the flag is consumed exactly once.
		const ui = useUiStore.getState();
		if (!ui.autoStartOrchestratorProjectIds.has(projectId)) return;
		ui.setAutoStartOrchestrator(projectId, false);
		openOrchestrator();
	}, [autoStartFlagged, embedded, openOrchestrator, orchestrator, projectId, startsInPlace, workspace?.kind]);
	// A Cloud standalone agent has no board: its one session is the agent.
	// Arriving on its project route leaves for Home.
	useEffect(() => {
		if (workspace?.standaloneAgent) void navigate({ to: "/", replace: true });
	}, [navigate, workspace?.standaloneAgent]);
	useSessionShortcut("open-orchestrator", () => {
		if (!projectId || projectId === STANDALONE_WORKSPACE_ID || isScratchpadWorkspace(workspace) || workspace?.shared) return;
		projectActions.openOrchestrator();
	}, !embedded && Boolean(projectId) && !projectActions.isSpawning && !isProvisioning);
	useSessionMenuAvailable(
		"open-orchestrator",
		!embedded && Boolean(projectId) && projectId !== STANDALONE_WORKSPACE_ID && !isScratchpadWorkspace(workspace) && !workspace?.shared && !projectActions.isSpawning && !isProvisioning,
	);
	const setProjectRestarting = useUiStore((state) => state.setProjectRestarting);
	const setOrchestratorReplacementError = useUiStore((state) => state.setOrchestratorReplacementError);
	const setOrchestratorStartupError = useUiStore((state) => state.setOrchestratorStartupError);
	const health = workspace ? orchestratorHealth(workspace, isProjectRestarting) : { state: "ok" as const };
	// Someone this project was shared with works through what was shared and
	// the owner's orchestrator: they can't start tasks or an orchestrator
	// here, so the board offers neither and doesn't ask them to.
	const guest = Boolean(workspace?.shared);
	// The archive itself is the shell's modal; the board only shows its count.
	const archivedCount = sessions.filter(isArchivedSession).length
		+ archivedProjectSessions(scopedSessions).filter(isOrchestratorSession).length;
	const activeSessions = sessions.filter((candidate) => !isArchivedSession(candidate));
	// Who is in each shared cloud session, read without joining any of them.
	const participantsBySession = useSessionParticipants(activeSessions, !hostId);
	const cloudBoard = !hostId && activeSessions.some((session) => Boolean(session.cloud));
	const { userId: cloudUserId } = useCloudCp(cloudBoard);
	// Share on a card, as the session header has it: only the session's own
	// organization shares it, once WorkOS enables sharing for that organization,
	// and a standalone agent shared with this person stays its owner's to share.
	const shareOffering = useCloudOffering(cloudBoard);
	const teams = useTeamsEnabled();
	const sharingEnabled = cloudBoard && shareOffering.features?.includes(SHARE_FEATURE) === true;
	const canShareSession = (session: WorkspaceSession): boolean => {
		if (!sharingEnabled || !session.cloud || session.isTerminated === true || isOrchestratorSession(session)) return false;
		if (session.cloud.orgId !== shareOffering.org?.id) return false;
		const owner = workspaces.find((candidate) => candidate.id === session.workspaceId);
		return !(owner?.standaloneAgent && owner.shared);
	};
	// The card the share dialog is for, kept while it closes so its content stays put.
	const [shareTarget, setShareTarget] = useState<WorkspaceSession | null>(null);
	const [shareOpen, setShareOpen] = useState(false);
	const shareTargetWorkspace = shareTarget ? workspaces.find((candidate) => candidate.id === shareTarget.workspaceId) : undefined;
	const boardSessions = activeSessions.map((session) =>
		session.status === "no_signal" || session.displayStatus === "No signal"
			? { ...session, kanbanColumn: "building" as const }
			: session,
	);
	// Search narrows the cards already loaded for this board; lanes and their
	// order are the grid's, so a match stays where it was. Each board scope
	// starts unfiltered (the local project route keeps this component mounted).
	const [searchQuery, setSearchQuery] = useState("");
	const [quickFilter, setQuickFilter] = useState<"all" | "attention" | "prs">("all");
	const [typeFilter, setTypeFilter] = useState<TaskType | "all">("all");
	const [boardViewMode, setBoardViewMode] = useState<"kanban" | "list">("kanban");
	const [searchScope, setSearchScope] = useState(scopeKey);
	if (searchScope !== scopeKey) {
		setSearchScope(scopeKey);
		setSearchQuery("");
		setQuickFilter("all");
		setTypeFilter("all");
	}
	// Typing narrows on a deferred render; clearing (or a new scope) restores
	// the whole board at once instead of one render with the old query.
	const deferredQuery = useDeferredValue(searchQuery);
	const deferredSearchQuery = searchQuery === "" ? "" : deferredQuery;
	const boardRef = useRef<HTMLDivElement>(null);
	const boardContentRef = useRef<HTMLDivElement>(null);
	const searchInputRef = useRef<HTMLInputElement>(null);
	const prefersReducedMotion = useReducedMotion() ?? false;
	const searching = boardSearchTokens(deferredSearchQuery).length > 0;
	const searchMatchedSessions = filterBoardSessions(boardSessions, deferredSearchQuery);
	const attentionCount = useMemo(
		() => boardSessions.filter((s) => sessionNeedsYou(toBoardSessionPresentation(s))).length,
		[boardSessions],
	);
	const withPrCount = useMemo(
		() => boardSessions.filter((s) => (s.prs?.length ?? 0) > 0).length,
		[boardSessions],
	);
	const readyCount = useMemo(
		() => boardSessions.filter((s) => toKanbanColumn(s.kanbanColumn, s.status) === "ready").length,
		[boardSessions],
	);
	const visibleBoardSessions = useMemo(() => {
		// An untyped session shows only under every type.
		const ofType = typeFilter === "all" ? searchMatchedSessions : searchMatchedSessions.filter((s) => s.taskType === typeFilter);
		if (quickFilter === "attention") {
			return ofType.filter((s) => sessionNeedsYou(toBoardSessionPresentation(s)));
		}
		if (quickFilter === "prs") {
			return ofType.filter((s) => (s.prs?.length ?? 0) > 0);
		}
		return ofType;
	}, [quickFilter, searchMatchedSessions, typeFilter]);
	const typeFilterOptions = [
		{ value: "all" as const, label: t("board.filter.allTypes") },
		...TASK_TYPES.map((type) => ({ value: type, label: t(`taskType.${type}`) })),
	];
	const searchMissed = searching && boardSessions.length > 0 && searchMatchedSessions.length === 0;
	const filterMissed = !searchMissed && (quickFilter !== "all" || typeFilter !== "all") && boardSessions.length > 0 && visibleBoardSessions.length === 0;
	const deliveryCounts = useMemo(() => {
		const counts = new Map<string, number>();
		for (const session of visibleBoardSessions) {
			const col = toKanbanColumn(session.kanbanColumn, session.status);
			counts.set(col, (counts.get(col) ?? 0) + 1);
		}
		return columns.map((col) => ({ column: col.column, dot: col.dot, count: counts.get(col.column) ?? 0 }));
	}, [columns, visibleBoardSessions]);
	const clearSearch = () => {
		setSearchQuery("");
		// The button that cleared it goes away with the empty state.
		requestAnimationFrame(() => searchInputRef.current?.focus());
	};
	// Cmd/Ctrl+F is find-in-chat's chord, claimed by whichever surface is in
	// front. The board takes it while its field is on screen, unless a dialog,
	// terminal, editor or another field has focus, or a chat on screen owns it.
	const canFocusSearch = useCallback(() => {
		const input = searchInputRef.current;
		if (!input || input.getClientRects().length === 0 || isSettingsPageOpen() || useUiStore.getState().archiveModal) return false;
		const focused = document.activeElement;
		if (focused === input) return true;
		if (focused instanceof Element && focused !== document.body) {
			if (focused.closest(BOARD_FIND_YIELDS_TO)) return false;
			if (boardRef.current?.contains(focused)) return true;
		}
		// A chat behind a tab stays laid out but inert, and takes no shortcut.
		return !Array.from(document.querySelectorAll("[data-chat-find-surface]")).some((surface) => !surface.closest("[inert]") && surface.getClientRects().length > 0);
	}, []);
	useAppShortcut("find-in-chat", () => {
		searchInputRef.current?.focus();
		searchInputRef.current?.select();
	}, true, canFocusSearch);
	const boardLabels = sessionsBoardLabels(t);
	const presentation = useBoardPresentation({
		projectId,
		isSuccess: localWorkspaceQuery.isSuccess,
		isError: localWorkspaceQuery.isError,
		hasProjects: workspaces.length > 0,
		hasWorkerSessions: projectHasWorkers,
	});
	const showStartup = !embedded && !hostId && presentation.showStartup;
	const showWelcome = !embedded && !hostId && presentation.showWelcome;
	// An orchestrator's board stays its lanes when empty, and a waiting task
	// with no worker yet still needs the board to be listed on.
	const showProjectEmpty = !embedded && waitingEntries.length === 0 && (hostId
		? connected && remoteProjectQuery.isSuccess && Boolean(workspace) && !projectHasWorkers
		: presentation.showProjectEmpty);
	// Memory and CPU monitoring is a developer tool: the light, the card chips
	// and the window behind them only exist with Diagnostics on in Developer mode.
	// They read this machine, so another machine's board shows none of them.
	const diagnostics = useDiagnosticsEnabled();
	// The light leads the board's actions, before the Task button, not in the archive bar.
	const memoryLight = diagnostics && !hostId ? <AppMemoryIndicator /> : null;
	// Per-session readings feed each card's resource chip. Chips are grey
	// unless the machine is tight and the card is part of the fix (idle, or
	// the single largest).
	const sessionMemory = useSessionMemory(projectId, !hostId).data;
	const memoryBySession = diagnostics ? sessionMemory : undefined;
	const pressure = usePressureState(!hostId);
	const chipToneOf = useMemo(() => {
		const now = Date.now();
		const facts = sessions
			.filter((session) => session.isTerminated !== true && !isOrchestratorSession(session))
			.map((session) => toSessionFacts(session, memoryBySession?.get(session.id), now));
		const largest = largestSession(facts);
		return (session: WorkspaceSession): ChipTone =>
			chipTone(pressure ?? "fine", facts.find((f) => f.id === session.id) ?? toSessionFacts(session, memoryBySession?.get(session.id), now), largest);
	}, [sessions, memoryBySession, pressure]);
	const hasArchive = archivedCount > 0;
	const terminateSession = useTerminateSession();
	const activeScopeRef = useRef(scopeKey);
	activeScopeRef.current = scopeKey;
	const openSession = useCallback((session: WorkspaceSession) => {
		if (session.kind === "worker") recordManualWorkerOpen(session.id, hostId);
		void navigate(sessionNavigateTarget(session.workspaceId, session.id, hostId));
	}, [navigate, hostId]);
	const openSessionArtifact = useCallback((session: WorkspaceSession, path: string) => {
		useUiStore.getState().requestWorkspaceFileOpen(session.id, path, hostId, "artifact");
		openSession(session);
	}, [openSession, hostId]);
	const openSessionArtifacts = useCallback((session: WorkspaceSession) => {
		const uiKey = sessionUiKey(session.id, hostId);
		useUiStore.getState().initializeInspectorSession(uiKey, Boolean(session.previewUrl), true);
		useUiStore.getState().setInspectorView(uiKey, "artifacts");
		useUiStore.getState().setInspectorOpen(uiKey, true);
		openSession(session);
	}, [openSession, hostId]);

	const restartOrchestrator = async () => {
		if (!projectId || isProjectRestarting || isProvisioning) return;
		const replaced = health.state === "agent_setting_changed"
			? workspace?.sessions.find((session) => session.id === health.orchestratorId)
			: orchestrator;
		if (hostId) {
			if (!connected) return;
			setProjectRestarting(projectId, true, hostId);
			setOrchestratorStartupError(projectId, null, hostId);
			try {
				const sessionId = await openRemoteOrchestrator(hostId, projectId, replaced, undefined, true, "restart");
				await queryClient.invalidateQueries({ queryKey: workspaceQueryKeyForHost(hostId) });
				if (activeScopeRef.current === scopeKey) void navigate(sessionNavigateTarget(projectId, sessionId, hostId));
			} catch (error) {
				setOrchestratorStartupError(projectId, error instanceof Error ? error.message : t("shell.couldNotSpawn"), hostId);
			} finally {
				setProjectRestarting(projectId, false, hostId);
			}
			return;
		}
		await restartProjectOrchestrator({
			projectId,
			replaceSessionId: replaced?.id,
			queryClient,
			navigate,
			setProjectRestarting,
			setOrchestratorReplacementError,
		});
	};

	const search = <ToolbarSearch persistent inputRef={searchInputRef} label={t("board.search")} query={searchQuery} onQueryChange={setSearchQuery} />;
	const actions = projectId && (!hostId || connected) ? (
		<>
			<ProjectTerminationFeedback projectId={projectId} hostId={hostId} />
			{memoryLight}
			{activeTerminal ? null : search}
			{guest ? null : <ProjectBoardActions actions={projectActions} placement="header" quiet={showProjectEmpty} cloud={workspace?.kind === CLOUD_PROJECT_KIND} />}
		</>
	) : hostOffline ? (
		<>
			{search}
			<HostOfflineStatus host={savedHost} label={hostLabel ?? ""} updatedAt={workspace ? remoteProjectQuery.dataUpdatedAt : undefined} />
		</>
	) : (
		<>
			{memoryLight}
			{search}
		</>
	);

	const showsLanes = !activeTerminal
		&& !(projectId && (isProvisioning || projectActions.isSpawning || autoStartPending))
		&& !(!hostId && (presentation.workspaceStartupState === "error" || localWorkspaceQuery.isError))
		&& !(hostOffline && !workspace)
		&& !(hostId && !workspace)
		&& !showWelcome
		&& !showProjectEmpty
		&& !searchMissed;
	// Empty lanes keep the board's colours; only cards make an entrance.
	const hasVisibleBoard = showsLanes && boardSessions.length > 0;

	// Staggered GSAP entrance matching the kanban mockup when opening a project board.
	const lastAnimatedScopeRef = useRef<string | null>(null);
	useEffect(() => {
		if (!hasVisibleBoard || boardViewMode !== "kanban") return;
		if (prefersReducedMotion) return;
		const root = boardContentRef.current;
		// Skip entrance fades when there is no real layout box (e.g. jsdom),
		// otherwise gsap.from leaves cards at opacity: 0 on the initial frame.
		if (!root || root.getBoundingClientRect().width === 0) return;
		if (lastAnimatedScopeRef.current === scopeKey) return;
		lastAnimatedScopeRef.current = scopeKey;

		const ctx = gsap.context(() => {
			gsap.from(".sb-delivery-bar", {
				scaleX: 0,
				transformOrigin: "left center",
				duration: 0.45,
				ease: "power3.out",
			});
			gsap.from('[data-testid="board-column"]', {
				y: 18,
				opacity: 0,
				duration: 0.42,
				stagger: 0.055,
				ease: "power3.out",
				clearProps: "transform,opacity",
			});
			gsap.from('[data-testid="board-session-card"]', {
				y: 12,
				opacity: 0,
				duration: 0.36,
				stagger: 0.028,
				delay: 0.08,
				ease: "power2.out",
				clearProps: "transform,opacity",
			});
		}, root);

		return () => ctx.revert();
	}, [boardViewMode, hasVisibleBoard, prefersReducedMotion, scopeKey]);

	const startingOrchestrator = !embedded && Boolean(projectId) && (isProvisioning || projectActions.isSpawning || autoStartPending);
	useTelemetrySurface("board", !startingOrchestrator);
	if (startingOrchestrator) {
		return <OrchestratorStartingChat
			cloud={workspace?.kind === CLOUD_PROJECT_KIND || autoStartPending}
			freestyle={startsInPlace || autoStartPending}
			coderWorkspaceUrl={workspace?.sessions.find((session) => session.kind === "orchestrator")?.cloud?.coderWorkspaceUrl}
			harness={workspace?.orchestratorAgent ?? workspace?.sessions.find((session) => session.kind === "orchestrator")?.provider}
		/>;
	}

	return (
		<div
			className="relative flex h-full min-h-0 flex-col bg-background text-foreground"
			data-board-has-sessions={showsLanes ? "true" : undefined}
			data-testid="board"
			data-telemetry-surface="board"
			ref={boardRef}
			data-host-id={hostId}
			data-project-id={projectId}
		>
			{embedded ? (
				<div className="flex shrink-0 items-center justify-end gap-2 px-3.5 pt-2">
					{search}
					{hostOffline && workspace ? <HostOfflineStatus host={savedHost} label={hostLabel ?? ""} updatedAt={remoteProjectQuery.dataUpdatedAt} /> : null}
				</div>
			) : (
			<PageTopbar
				lead={showWelcome ? undefined : terminals.shells.length > 0 ? (
					<ProjectTerminalTabs terminals={terminals} boardLabel={hostLabel ? `${boardLabel} · ${hostLabel}` : boardLabel} />
				) : (
					<PageTopbarTitle
						data-testid="board-topbar-label"
					>
						{boardLabel}
						{hostLabel ? <span className="truncate text-muted-foreground">· {hostLabel}</span> : null}
					</PageTopbarTitle>
				)}
				actions={showWelcome ? undefined : actions}
			/>
			)}
			{activeTerminal ? (
				<ProjectTerminalPanel shell={activeTerminal} projectPath={workspace?.path ?? ""} projectId={projectId ?? ""} hostId={hostId} />
			) : (
			<>
			{connected && remoteProjectQuery.isError ? <p role="alert" className="px-4 py-3 text-sm text-destructive">{t("shell.couldNotLoadProjects")}</p> : null}
			{hostId && remoteProjectQuery.isSuccess && !workspace ? <p role="alert" className="px-4 py-3 text-sm text-destructive">{t("session.notFound")}</p> : null}

			<div className={cn("min-h-0 flex-1 overflow-hidden", hostOffline && workspace && "opacity-75")} data-host-offline={hostOffline && workspace ? "" : undefined}>
				{/* An empty board already leads with Orchestrator, so "none running" is not repeated over it. */}
				{!embedded && projectId && !guest && health.state !== "ok" && !(health.state === "missing" && showProjectEmpty) && (!hostId || connected) ? (
					<div className="mx-3 my-3 flex items-center gap-3 rounded-(--radius-row) bg-(--group) px-3.5 py-2.5 text-sm text-muted-foreground">
						<AlertTriangle className="size-icon-base shrink-0 text-warning" aria-hidden="true" />
						<span className="min-w-0 flex-1">{health.message}</span>
						{health.state === "agent_setting_changed" ? (
							// A changed agent setting leaves the running orchestrator working,
							// so restarting it is offered, not pressed for.
							<Button type="button" size="sm" disabled={isProjectRestarting} onClick={() => void restartOrchestrator()} variant="secondary">
								<RotateCw className="size-3.5" aria-hidden="true" />
								{t("shell.restart")}
							</Button>
						) : null}
					</div>
				) : null}
			{!embedded && workspace?.folderMissing ? (
				<div className="mx-3 my-3 flex items-center gap-3 rounded-md border border-border bg-surface px-3 py-2 text-xs text-muted-foreground">
					<AlertTriangle className="size-icon-base shrink-0 text-warning" aria-hidden="true" />
					<span className="min-w-0 flex-1">{t("home.folderMissing")}</span>
				</div>
			) : null}
			{!embedded && projectId && isProvisioning ? (
				<div
					className="mx-3 my-3 flex items-center gap-3 rounded-md border border-border bg-surface px-3 py-2 text-xs text-muted-foreground"
					role="status"
				>
					<span
						className="size-icon-base shrink-0 animate-spin rounded-full border-2 border-current border-r-transparent"
						aria-hidden="true"
					/>
					<span className="min-w-0 flex-1">
						{t("shell.provisioning", { defaultValue: "Setting up the project — starting the orchestrator…" })}
					</span>
				</div>
			) : null}
				{!hostId && (presentation.workspaceStartupState === "error" || localWorkspaceQuery.isError) ? (
					<p className="py-10 text-center text-xs text-passive">{t("shell.couldNotLoadSessions")}</p>
				) : hostOffline && !workspace ? (
					<div className="flex h-full min-h-0 items-center justify-center overflow-y-auto" data-testid="board-host-offline-empty">
						<div className="flex w-full max-w-xl flex-col items-center px-4 pb-empty-offset-y text-center">
							<h2 className="text-subtitle font-semibold tracking-tight text-foreground">{hostLabel}</h2>
							<p className="mt-2 text-md-sm leading-relaxed text-muted-foreground">{t(hostOfflineReasonKey(savedHost))}</p>
						</div>
					</div>
				) : hostId && !workspace ? null : showWelcome ? (
				<BoardWelcome />
				) : showProjectEmpty ? (
					<ProjectBoardEmpty
						orchestratorStarted={Boolean(projectActions.orchestrator)}
						projectActions={guest ? undefined : projectActions}
						hostId={hostId}
						offer={projectId && !hostId ? <ProjectImportOffer className="w-full text-left" projectId={projectId} /> : null}
					/>
				) : searchMissed ? (
					<div className="flex h-full min-h-0 flex-col items-center justify-center gap-1 px-4 pb-empty-offset-y text-center" data-testid="board-search-empty">
						<p className="text-control font-medium text-foreground" role="status">
							{t("board.searchNoMatches", { query: deferredSearchQuery.trim() })}
						</p>
						<Button type="button" variant="quiet" size="sm" onClick={clearSearch}>
							{t("board.searchClear")}
						</Button>
					</div>
				) : (
					<div
						className="flex h-full min-h-0 flex-col"
						ref={boardContentRef}
					>
						{boardSessions.length > 0 ? (
							<div className="sb-header" data-testid="board-live-header">
								<div className="sb-header-row">
									<div className="sb-summary">
										<span className="sb-summary-live">
											<span className="sb-live-dot" aria-hidden="true" />
											{wholeProject && workerLimit !== null && workerQueue.data
												? t("board.header.activeOfLimit", { active: workerQueue.data.active, limit: workerLimit })
												: t("board.header.activeWorkers", { count: boardSessions.length })}
										</span>
										{attentionCount > 0 ? (
											<>
												<span aria-hidden="true" className="opacity-35">·</span>
												<span>{t("board.header.waitingTurn", { count: attentionCount })}</span>
											</>
										) : null}
										{readyCount > 0 ? (
											<>
												<span aria-hidden="true" className="opacity-35">·</span>
												<span>{t("board.header.readyToMerge", { count: readyCount })}</span>
											</>
										) : null}
									</div>
									<div className="sb-controls">
										<Segmented
											aria-label={t("board.filter.label")}
											className="w-auto shrink-0"
											display="full"
											value={quickFilter}
											onValueChange={(next) => setQuickFilter(next as "all" | "attention" | "prs")}
										>
											<SegmentedItem className="flex-none gap-1.5 px-3" value="all">
												{t("board.filter.all")} <span className="tabular-nums text-muted-foreground">{boardSessions.length}</span>
											</SegmentedItem>
											<SegmentedItem className="flex-none gap-1.5 px-3" value="attention">
												{t("board.filter.attention")} <span className="tabular-nums text-muted-foreground">{attentionCount}</span>
											</SegmentedItem>
											<SegmentedItem className="flex-none gap-1.5 px-3" value="prs">
												{t("board.filter.prs")} <span className="tabular-nums text-muted-foreground">{withPrCount}</span>
											</SegmentedItem>
										</Segmented>
										{/* Seven choices, so a menu rather than a Segmented (two to five). */}
										<SettingsOptionMenu
											aria-label={`${t("board.filter.type")}: ${typeFilterOptions.find((option) => option.value === typeFilter)?.label ?? ""}`}
											value={typeFilter}
											options={typeFilterOptions}
											onChange={setTypeFilter}
											menuAlign="start"
											triggerClassName="h-10 w-auto shrink-0"
										/>
										<Segmented
											aria-label={t("board.view.label")}
											className="w-auto shrink-0"
											display="full"
											value={boardViewMode}
											onValueChange={(next) => setBoardViewMode(next as "kanban" | "list")}
										>
											<SegmentedItem className="flex-none px-3" value="kanban">{t("board.view.kanban")}</SegmentedItem>
											<SegmentedItem className="flex-none px-3" value="list">{t("board.view.list")}</SegmentedItem>
										</Segmented>
									</div>
								</div>
								<div className="sb-delivery-bar" aria-hidden="true">
									{deliveryCounts.map((seg) =>
										seg.count > 0 ? (
											<span key={seg.column} style={{ flexGrow: seg.count, backgroundColor: seg.dot }} />
										) : null,
									)}
								</div>
							</div>
						) : null}
						{waitingEntries.length > 0 ? (
							<div className="sb-waiting-wrap">
								<WaitingTasks entries={waitingEntries} onRemove={(id) => removeQueued.mutate(id)} />
							</div>
						) : null}

						<div className="min-h-0 flex-1 overflow-hidden">
							<AnimatePresence initial={false} mode="wait">
							{filterMissed ? (
								<motion.div
									key="filter-empty"
									initial={prefersReducedMotion ? false : { opacity: 0, y: 6 }}
									animate={{ opacity: 1, y: 0 }}
									exit={prefersReducedMotion ? undefined : { opacity: 0 }}
									transition={{ duration: 0.16 }}
									className="flex h-full min-h-0 flex-col items-center justify-center gap-2 px-4 text-center"
									data-testid="board-filter-empty"
								>
									<p className="text-sm font-medium text-foreground">{t("board.filter.empty")}</p>
									<Button type="button" variant="quiet" size="sm" onClick={() => { setQuickFilter("all"); setTypeFilter("all"); }}>
										{t("board.filter.showAll")}
									</Button>
								</motion.div>
							) : boardViewMode === "list" ? (
								<motion.div
									key={`list-${quickFilter}-${typeFilter}`}
									initial={prefersReducedMotion ? false : { opacity: 0, y: 8 }}
									animate={{ opacity: 1, y: 0 }}
									exit={prefersReducedMotion ? undefined : { opacity: 0, y: -4 }}
									transition={{ duration: 0.18, ease: [0.2, 0.8, 0.2, 1] }}
									className="sb-list-wrap"
									data-testid="board-list-view"
								>
									<div className="sb-list-panel">
										{visibleBoardSessions.map((session) => {
											const status = getBoardSessionStatusView(
												toBoardSessionPresentation(session),
												(key, values) => t(key as MessageKey, values),
											);
											const branchText = sessionBranchPresentation(session).branch;
											return (
												<button
													key={session.id}
													type="button"
													className="sb-list-row"
													data-testid="board-list-row"
													onClick={() => openSession(session)}
												>
													<div className="min-w-0"><BoardStatusPill details status={status} /></div>
													<span className="truncate text-sm font-medium text-foreground">{session.title}</span>
													<span className="sb-list-branch truncate font-mono text-xs text-muted-foreground">{branchText ?? ""}</span>
													<span className="inline-flex min-w-0 items-center gap-1.5 text-xs text-muted-foreground">
														<AgentAvatar provider={session.provider} />
														<span className="truncate">{agentLabel(session.provider)}</span>
													</span>
													<span className="sb-list-refs flex items-center justify-end gap-1.5">
														{(session.prs ?? []).slice(0, 2).map((pr) => (
															<span
																key={pr.url || pr.number}
																className="inline-flex items-center text-xs font-medium"
																data-board-ref-chip={`pr-${pr.state}`}
															>
																<span>#{pr.number}</span>
															</span>
														))}
													</span>
													<span className="text-right tabular-nums text-xs text-muted-foreground">
														{formatTimeCompact(session.updatedAt)}
													</span>
												</button>
											);
										})}
									</div>
								</motion.div>
							) : (
								<motion.div
									key={`kanban-${quickFilter}-${typeFilter}`}
									initial={prefersReducedMotion ? false : { opacity: 0, y: 6 }}
									animate={{ opacity: 1, y: 0 }}
									exit={prefersReducedMotion ? undefined : { opacity: 0 }}
									transition={{ duration: 0.16, ease: [0.2, 0.8, 0.2, 1] }}
									className="h-full min-h-0"
								>
									<SessionsBoardGridView
										columns={columns}
										emptyColumnLabel={quickFilter !== "all" || typeFilter !== "all" ? t("board.column.empty") : undefined}
										key={scopeKey}
										labels={boardLabels}
										renderSessionCard={(session) => (
											<BoardSessionCardAdapter
												participants={participantsBySession.get(session.id)}
												me={cloudUserId}
												memory={memoryBySession?.get(session.id)}
												memoryTone={chipToneOf(session)}
												onOpen={() => openSession(session)}
												onOpenArtifact={(path) => openSessionArtifact(session, path)}
												onOpenArtifacts={() => openSessionArtifacts(session)}
												onTerminate={!hostId || connected ? ({ deleteArtifacts }) => terminateSession.mutate({ ...session, deleteArtifacts }) : undefined}
												onShare={canShareSession(session) ? () => {
													setShareTarget(session);
													setShareOpen(true);
												} : undefined}
												session={session}
											/>
										)}
										sessions={visibleBoardSessions}
									/>
								</motion.div>
							)}
							</AnimatePresence>
						</div>
					</div>
				)}
			</div>

			{hasArchive ? (
				// Even 4px gap to the divider and the panel's bottom and left edges; the
				// 30px button puts its text on the same line as the sidebar's Sign in.
				<div className="flex shrink-0 items-center border-t border-border p-1">
					<Button
						aria-haspopup="dialog"
						aria-label={t("shell.archivedSessionsAria", { count: archivedCount })}
						data-testid="board-archive-button"
						// The shell's archive modal, the same one the sidebar and Cmd+K open.
						onClick={(event) => useUiStore.getState().openArchive({ projectId, hostId, board: { orchestratorId }, returnFocus: event.currentTarget })}
						// The xs button at 30px (no Button size is 30).
						className="h-7.5 gap-1 px-2 text-xs"
						size="none"
						type="button"
						variant="quiet"
					>
						<Archive className="size-icon-sm" aria-hidden="true" />
						{t("shell.archivedSessions")}
						<span className="tabular-nums text-passive">{archivedCount}</span>
					</Button>
				</div>
			) : null}
			</>
			)}
			<LocalStartupCurtain show={showStartup} />
			{shareTarget?.cloud ? (
				<ShareSessionDialog
					open={shareOpen}
					onOpenChange={setShareOpen}
					orgId={shareTarget.cloud.orgId}
					projectId={shareTarget.workspaceId}
					sessionId={shareTarget.id}
					sessionName={shareTarget.title}
					projectName={shareTargetWorkspace?.name}
					people={teams}
					standaloneAgent={shareTargetWorkspace?.standaloneAgent}
					viewOnly={Boolean(shareTarget.cloud.automationRunId)}
				/>
			) : null}
		</div>
	);
}
