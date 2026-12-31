import {
	attentionZone,
	isOrchestratorSession,
	sessionNeedsAttention,
	sortedWorkerSessions,
	ownScratchpadWorkspaces,
	STANDALONE_PROJECT_KIND,
	STANDALONE_WORKSPACE_ID,
	CLOUD_PROJECT_KIND,
	type WorkspaceSession,
	type WorkspaceSummary,
} from "../types/workspace";
import { sessionUiKey } from "./hosts";
import { getSessionRowIndicator, sessionNeedsInput } from "./session-presentation";

/**
 * Items listed in `order` keep that order; items it has never seen are placed
 * before (`"start"`) or after (`"end"`) the ones it has. The sidebar uses this
 * for drag-reordered projects and sessions.
 */
export function applyOrder<T>(
	items: readonly T[],
	idOf: (item: T) => string,
	order: readonly string[],
	unplaced: "start" | "end",
): T[] {
	if (order.length === 0) return [...items];
	const byId = new Map(items.map((item) => [idOf(item), item]));
	const placed = order.flatMap((id) => {
		const item = byId.get(id);
		return item ? [item] : [];
	});
	const placedIds = new Set(order);
	const rest = items.filter((item) => !placedIds.has(idOf(item)));
	return unplaced === "start" ? [...rest, ...placed] : [...placed, ...rest];
}

/** Stable partition: pinned ids first, each group keeping its incoming order. */
export function pinnedFirst<T>(items: readonly T[], idOf: (item: T) => string, pinnedIds: readonly string[]): T[] {
	if (pinnedIds.length === 0) return [...items];
	const pinned = new Set(pinnedIds);
	return [...items.filter((item) => pinned.has(idOf(item))), ...items.filter((item) => !pinned.has(idOf(item)))];
}

/** A worker the user pinned. Pins live in the session's own sidebar group. */
export function isPinnedWorker(session: WorkspaceSession): boolean {
	return session.isPinned === true && !isOrchestratorSession(session);
}

/**
 * A group's saved drag order, kept per part. A row that gains or loses its pin
 * after the drag is new to its part, so a fresh pin still lands on top instead
 * of taking the slot it had while unpinned.
 */
export type GroupOrder = { readonly pinned: readonly string[]; readonly rest: readonly string[] };

export const EMPTY_GROUP_ORDER: GroupOrder = { pinned: [], rest: [] };

/** Splits a group's shown order into its parts, by each session's pin now. */
export function splitGroupOrder(order: readonly string[], sessions: readonly WorkspaceSession[]): GroupOrder {
	const pinned = new Set(sessions.filter(isPinnedWorker).map((session) => session.id));
	return { pinned: order.filter((id) => pinned.has(id)), rest: order.filter((id) => !pinned.has(id)) };
}

/**
 * Drops each listed session from the saved part it no longer belongs to, so a
 * session that loses or regains its pin is new to its part and is not put back
 * in its old slot. Sessions that kept their pin state keep their drag order.
 * Returns `order` itself when nothing changed.
 */
export function pruneGroupOrder(order: GroupOrder, sessions: readonly WorkspaceSession[]): GroupOrder {
	const listed = new Set(sessions.map((session) => session.id));
	const pinnedNow = new Set(sessions.filter(isPinnedWorker).map((session) => session.id));
	const pinned = order.pinned.filter((id) => !listed.has(id) || pinnedNow.has(id));
	const rest = order.rest.filter((id) => !listed.has(id) || !pinnedNow.has(id));
	return pinned.length === order.pinned.length && rest.length === order.rest.length ? order : { pinned, rest };
}

/**
 * One sidebar group's sessions (a project's, or the Sessions section's) in
 * the order the group lists them: its pinned workers on top, newest pin first,
 * then everything else. A drag order reorders each part within itself, so a
 * drag never moves a row across the pin boundary. `arrangeRest` sorts the
 * unpinned part further (a project floats sessions that need attention).
 */
export function orderGroupSessions(
	sessions: readonly WorkspaceSession[],
	order: GroupOrder,
	arrangeRest: (rest: WorkspaceSession[]) => WorkspaceSession[] = (rest) => rest,
): WorkspaceSession[] {
	const pinned = sessions.filter(isPinnedWorker).sort((a, b) => pinnedTime(b) - pinnedTime(a));
	const rest = sessions.filter((session) => !isPinnedWorker(session));
	const idOf = (session: WorkspaceSession) => session.id;
	return [...applyOrder(pinned, idOf, order.pinned, "start"), ...arrangeRest(applyOrder(rest, idOf, order.rest, "start"))];
}

/**
 * A local project of this person's own lists only its orchestrators, each with
 * the workers it created. Cloud, shared, remote-host and projectless groups list
 * their sessions directly.
 */
export function listsOrchestratorRows(workspace: WorkspaceSummary): boolean {
	return (
		!workspace.hostId &&
		!workspace.shared &&
		!workspace.standaloneAgent &&
		workspace.id !== STANDALONE_WORKSPACE_ID &&
		workspace.kind !== STANDALONE_PROJECT_KIND &&
		workspace.kind !== CLOUD_PROJECT_KIND
	);
}

export type OrchestratorGroup = {
	orchestrator: WorkspaceSession;
	workers: WorkspaceSession[];
	/** It has created a worker the list still knows, ended ones included. */
	hasListedWorkers: boolean;
};

/** A project's live orchestrators, oldest first, each with its live workers. */
export function orchestratorGroups(sessions: WorkspaceSession[]): OrchestratorGroup[] {
	const live = sessions.filter((session) => session.isTerminated !== true);
	const workers = sortedWorkerSessions(live);
	const created = (session: WorkspaceSession) => Date.parse(session.createdAt ?? "") || 0;
	return live
		.filter(isOrchestratorSession)
		.sort((a, b) => created(a) - created(b))
		.map((orchestrator) => ({
			orchestrator,
			workers: workers.filter((worker) => worker.orchestratorSessionId === orchestrator.id),
			hasListedWorkers: sessions.some(
				(session) => session.orchestratorSessionId === orchestrator.id && !isOrchestratorSession(session),
			),
		}));
}

/** Key of one orchestrator's worker order in `sessionOrders`. */
export function orchestratorOrderKey(orchestratorId: string, hostId?: string): string {
	return sessionUiKey(`orchestrator:${orchestratorId}`, hostId);
}

export type ProjectSort = "manual" | "activity" | "name";
export type ProjectFilters = { readonly needsReply: boolean; readonly activeOnly: boolean };

export const NO_PROJECT_FILTERS: ProjectFilters = { needsReply: false, activeOnly: false };

/** How the person narrows and orders the project list. */
export type ProjectView = {
	/** Saved drag order of the local project list. */
	projectOrder?: readonly string[];
	/** Projects pinned to the top of the local list. */
	pinnedProjectIds?: readonly string[];
	/** Projects hidden by hand, keyed by `sessionUiKey(projectId, hostId)`. */
	hiddenProjectKeys?: readonly string[];
	filters?: ProjectFilters;
	sort?: ProjectSort;
	/** The project on screen, by the same key: it is listed whatever the rest says. */
	openProjectKey?: string;
};

type ArrangedProjects = { all: WorkspaceSummary[]; listed: WorkspaceSummary[] };

export function projectKey(workspace: WorkspaceSummary): string {
	return sessionUiKey(workspace.id, workspace.hostId);
}

/**
 * What a project asks of the person, over every live session, workers included:
 * a question outranks a red alert, as on a collapsed project's row.
 */
export function projectMarker(workspace: WorkspaceSummary): "input" | "attention" | null {
	const live = workspace.sessions.filter((session) => session.isTerminated !== true);
	if (live.some(sessionNeedsInput)) return "input";
	return live.some((session) => getSessionRowIndicator(session) === "attention") ? "attention" : null;
}

/**
 * When something last happened in a project: a message, or the agent changing
 * what it is doing. Renames, pins and pull request polling also touch
 * `updatedAt`, so it is left out, and so is the stamp a teardown writes.
 */
function projectActivityTime(workspace: WorkspaceSummary): number {
	let latest = 0;
	for (const session of workspace.sessions) {
		for (const value of [
			session.createdAt,
			session.lastUserMessageAt,
			session.lastInteractionAt,
			session.activity?.state === "exited" ? undefined : session.activity?.lastActivityAt,
		]) {
			const time = value ? Date.parse(value) : NaN;
			if (time > latest) latest = time;
		}
	}
	return latest;
}

/** Stable, so ties keep the saved order. */
function sortProjects(projects: WorkspaceSummary[], sort: ProjectSort): WorkspaceSummary[] {
	if (sort === "name") return [...projects].sort((a, b) => a.name.localeCompare(b.name, undefined, { numeric: true, sensitivity: "base" }));
	if (sort === "activity") {
		const times = new Map(projects.map((project) => [project, projectActivityTime(project)]));
		return [...projects].sort((a, b) => times.get(b)! - times.get(a)!);
	}
	return projects;
}

/**
 * The one place the project list is filtered and ordered: the local list, the
 * other computers' lists and the keyboard shortcuts all read it, so they agree.
 * `projects` are the local projects, without the Sessions section's.
 */
export function arrangeSidebarProjects({
	projects,
	remoteWorkspaces = [],
	projectOrder = [],
	pinnedProjectIds = [],
	hiddenProjectKeys = [],
	filters = NO_PROJECT_FILTERS,
	sort = "manual",
	openProjectKey,
}: ProjectView & { projects: readonly WorkspaceSummary[]; remoteWorkspaces?: readonly WorkspaceSummary[] }): {
	local: ArrangedProjects;
	remote: ArrangedProjects;
	hidden: WorkspaceSummary[];
} {
	const idOf = (workspace: WorkspaceSummary) => workspace.id;
	const local = pinnedFirst(sortProjects(applyOrder(projects, idOf, projectOrder, "start"), sort), idOf, pinnedProjectIds);
	// Another computer's projects stay under it and are ordered among themselves.
	const hosts = [...new Set(remoteWorkspaces.map((workspace) => workspace.hostId))];
	const remote = hosts.flatMap((hostId) => sortProjects(remoteWorkspaces.filter((workspace) => workspace.hostId === hostId), sort));

	const hiddenKeys = new Set(hiddenProjectKeys);
	const passes = (workspace: WorkspaceSummary) => {
		const key = projectKey(workspace);
		if (key === openProjectKey) return true;
		if (hiddenKeys.has(key)) return false;
		if (filters.needsReply && projectMarker(workspace) !== "input") return false;
		return !filters.activeOnly || workspace.sessions.some((session) => session.isTerminated !== true);
	};
	const arranged = (all: WorkspaceSummary[]) => ({ all, listed: all.filter(passes) });
	return {
		local: arranged(local),
		remote: arranged(remote),
		hidden: [...local, ...remote].filter((workspace) => !passes(workspace)),
	};
}

/**
 * The full order after a drag among the listed ids: they are written back into
 * the slots listed ids held, so the others keep their exact place.
 */
export function mergeVisibleOrder(full: readonly string[], listed: readonly string[]): string[] {
	const moved = new Set(listed);
	let next = 0;
	return full.map((id) => (moved.has(id) ? listed[next++] : id));
}

export type SidebarNavSession = {
	sessionId: string;
	projectId: string;
	hostId?: string;
	session: WorkspaceSession;
};

export type SidebarOrderInput = ProjectView & {
	workspaces: readonly WorkspaceSummary[];
	remoteWorkspaces?: readonly WorkspaceSummary[];
	/** Drag order of each project's sessions, keyed by `sessionUiKey(projectId, hostId)`. */
	sessionOrders?: Readonly<Record<string, readonly string[]>>;
	/** Orchestrators whose workers are shown. */
	expandedOrchestratorIds?: readonly string[];
};

/**
 * Sessions the sidebar lists for one project, terminated ones dropped: its
 * orchestrators and their shown workers, or its workers where it has no
 * orchestrator rows.
 */
function listedSessions(
	workspace: WorkspaceSummary,
	sessionOrders: SidebarOrderInput["sessionOrders"],
	expandedOrchestratorIds: readonly string[],
): WorkspaceSession[] {
	// The published order is what the group shows now, so splitting it by each
	// session's current pin reproduces that list exactly.
	const ordered = (sessions: WorkspaceSession[], key: string) =>
		orderGroupSessions(sessions, splitGroupOrder(sessionOrders?.[key] ?? [], sessions));
	if (listsOrchestratorRows(workspace)) {
		return orchestratorGroups(workspace.sessions).flatMap(({ orchestrator, workers }) => [
			orchestrator,
			...(expandedOrchestratorIds.includes(orchestrator.id)
				? ordered(workers, orchestratorOrderKey(orchestrator.id, workspace.hostId))
				: []),
		]);
	}
	const visible = sortedWorkerSessions(workspace.sessions).filter((session) => session.isTerminated !== true);
	return ordered(visible, sessionUiKey(workspace.id, workspace.hostId));
}

/**
 * Every session reachable from the sidebar, in the order the sidebar shows
 * them: Sessions (the projectless agents), then projects (pinned first) in the
 * user's order, then remote hosts. Each group lists its own pinned sessions
 * first. A session is listed once, keyed by host. Keyboard navigation and the
 * ⌘1–9 jump both walk this list so they always agree with what is on screen.
 */
export function buildSidebarSessionOrder({
	workspaces,
	remoteWorkspaces = [],
	sessionOrders,
	expandedOrchestratorIds = [],
	...view
}: SidebarOrderInput): SidebarNavSession[] {
	const entries: SidebarNavSession[] = [];
	const seen = new Set<string>();
	const add = (session: WorkspaceSession, workspace: WorkspaceSummary) => {
		const key = sessionUiKey(session.id, session.hostId ?? workspace.hostId);
		if (seen.has(key)) return;
		seen.add(key);
		entries.push({
			sessionId: session.id,
			projectId: workspace.id,
			hostId: session.hostId ?? workspace.hostId,
			session,
		});
	};

	const scratchpads = ownScratchpadWorkspaces(workspaces);
	// The Sessions section, above Projects, lists its local sessions and the
	// person's Cloud standalone agents as one list, in its own order; each agent
	// still routes by its project.
	const scratchpadOf = new Map(scratchpads.flatMap((workspace) => workspace.sessions.map((session) => [session.id, workspace] as const)));
	const scratchpad: WorkspaceSummary = {
		...(scratchpads.find((workspace) => workspace.kind === STANDALONE_PROJECT_KIND) ??
			{ id: STANDALONE_WORKSPACE_ID, name: "", kind: STANDALONE_PROJECT_KIND, path: "" }),
		sessions: scratchpads.flatMap((workspace) => workspace.sessions),
	};
	for (const session of listedSessions(scratchpad, sessionOrders, expandedOrchestratorIds)) add(session, scratchpadOf.get(session.id) ?? scratchpad);
	const projects = workspaces.filter((workspace) => !scratchpads.includes(workspace));
	const arranged = arrangeSidebarProjects({ ...view, projects, remoteWorkspaces });
	for (const workspace of [...arranged.local.listed, ...arranged.remote.listed]) {
		for (const session of listedSessions(workspace, sessionOrders, expandedOrchestratorIds)) add(session, workspace);
	}
	return entries;
}

function pinnedTime(session: WorkspaceSession): number {
	return session.pinnedAt ? new Date(session.pinnedAt).getTime() || 0 : 0;
}

export function sessionWantsAttention(session: WorkspaceSession): boolean {
	return attentionZone(session) === "merge" || sessionNeedsAttention(session);
}

type NavCursor = { sessionId?: string; hostId?: string };

function indexOfCurrent<T extends { sessionId: string; hostId?: string }>(list: readonly T[], current: NavCursor): number {
	if (!current.sessionId) return -1;
	return list.findIndex((entry) => entry.sessionId === current.sessionId && (entry.hostId ?? "") === (current.hostId ?? ""));
}

/**
 * The entry `direction` steps from the current session, wrapping at the ends,
 * optionally skipping entries that fail `accept`. With no current session
 * (home, a project board) forward starts at the first entry and backward at
 * the last. The current session itself is never returned.
 */
export function stepSessionNav<T extends { sessionId: string; hostId?: string }>(
	list: readonly T[],
	current: NavCursor,
	direction: -1 | 1,
	accept: (entry: T) => boolean = () => true,
): T | undefined {
	const currentIndex = indexOfCurrent(list, current);
	const start = currentIndex === -1 ? (direction === 1 ? -1 : list.length) : currentIndex;
	for (let step = 1; step <= list.length; step += 1) {
		const index = (((start + direction * step) % list.length) + list.length) % list.length;
		if (index === currentIndex) return undefined;
		if (accept(list[index])) return list[index];
	}
	return undefined;
}
