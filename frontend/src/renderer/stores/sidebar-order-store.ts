import { create } from "zustand";
import { type GroupOrder, NO_PROJECT_FILTERS, type ProjectFilters, type ProjectSort } from "../lib/sidebar-order";

export const PROJECT_ORDER_STORAGE_KEY = "ao.sidebar.project-order";
const PENDING_CREATED_PROJECTS_STORAGE_KEY = "ao.sidebar.pending-created-projects";
export const PINNED_PROJECTS_STORAGE_KEY = "ao.sidebar.pinned-projects";
export const EXPANDED_ORCHESTRATORS_STORAGE_KEY = "ao.sidebar.expanded-orchestrators";
export const ORCHESTRATORS_WITH_WORKERS_STORAGE_KEY = "ao.sidebar.orchestrators-with-workers";

export const HIDDEN_PROJECTS_STORAGE_KEY = "ao.sidebar.hidden-projects";
export const PROJECT_FILTERS_STORAGE_KEY = "ao.sidebar.project-filters";
export const PROJECT_SORT_STORAGE_KEY = "ao.sidebar.project-sort";

function readStoredFilters(): ProjectFilters {
	try {
		const saved = JSON.parse(window.localStorage.getItem(PROJECT_FILTERS_STORAGE_KEY) ?? "null") as Partial<ProjectFilters> | null;
		return { needsReply: saved?.needsReply === true, activeOnly: saved?.activeOnly === true };
	} catch {}
	return NO_PROJECT_FILTERS;
}

function readStoredSort(): ProjectSort {
	try {
		const saved = window.localStorage.getItem(PROJECT_SORT_STORAGE_KEY);
		if (saved === "activity" || saved === "name") return saved;
	} catch {}
	return "manual";
}

function store(storageKey: string, value: unknown) {
	try {
		window.localStorage.setItem(storageKey, typeof value === "string" ? value : JSON.stringify(value));
	} catch {}
}

function readStoredOrder(storageKey: string): string[] {
	try {
		const saved: unknown = JSON.parse(window.localStorage.getItem(storageKey) ?? "null");
		if (Array.isArray(saved)) return [...new Set(saved.filter((id): id is string => typeof id === "string"))];
	} catch {}
	return [];
}

type SidebarOrderState = {
	/** Persisted project order shared by creation, sidebar drag, and navigation. */
	projectOrder: string[];
	/** Creation priority retained until a snapshot includes the new project. */
	pendingCreatedProjectIds: string[];
	/** Projects pinned above the rest of the list. Order within comes from `projectOrder`. */
	pinnedProjectIds: string[];
	/** Display order of each mounted project's sessions, keyed by `sessionUiKey(projectId, hostId)`. */
	sessionOrders: Record<string, string[]>;
	/** Each group's drag order, kept while its rows are not mounted (a filtered or hidden project). */
	groupOrders: Record<string, GroupOrder>;
	setGroupOrder: (groupKey: string, order: GroupOrder) => void;
	/** Orchestrators whose workers are shown; all start collapsed. */
	expandedOrchestratorIds: string[];
	setOrchestratorExpanded: (orchestratorId: string, expanded: boolean) => void;
	/** Orchestrators seen with a worker: a deleted worker leaves no other trace. */
	orchestratorIdsWithWorkers: string[];
	noteOrchestratorWorkers: (orchestratorId: string) => void;
	setProjectOrder: (order: readonly string[], pendingCreatedProjectIds?: readonly string[]) => void;
	moveProjectToTop: (projectId: string) => void;
	setProjectPinned: (projectId: string, pinned: boolean) => void;
	/** Projects hidden by hand, keyed by `sessionUiKey(projectId, hostId)`. A new project is in no list, so it shows. */
	hiddenProjectKeys: string[];
	setHiddenProjectKeys: (keys: readonly string[]) => void;
	projectFilters: ProjectFilters;
	setProjectFilters: (filters: ProjectFilters) => void;
	projectSort: ProjectSort;
	setProjectSort: (sort: ProjectSort) => void;
	/** A project just added shows, even under an id that was hidden before. */
	unhideProject: (key: string) => void;
	reconcileProjectOrder: (projectIds: readonly string[]) => void;
	setSessionOrder: (projectKey: string, order: readonly string[]) => void;
	clearSessionOrder: (projectKey: string) => void;
};

/**
 * Project order survives renderer restarts. The Sidebar also publishes its
 * mounted session lists here so keyboard navigation follows the visible order.
 */
export const useSidebarOrderStore = create<SidebarOrderState>((set, get) => ({
	projectOrder: readStoredOrder(PROJECT_ORDER_STORAGE_KEY),
	pendingCreatedProjectIds: readStoredOrder(PENDING_CREATED_PROJECTS_STORAGE_KEY),
	pinnedProjectIds: readStoredOrder(PINNED_PROJECTS_STORAGE_KEY),
	sessionOrders: {},
	groupOrders: {},
	setGroupOrder: (groupKey, order) => set((state) => ({ groupOrders: { ...state.groupOrders, [groupKey]: order } })),
	expandedOrchestratorIds: readStoredOrder(EXPANDED_ORCHESTRATORS_STORAGE_KEY),
	setOrchestratorExpanded: (orchestratorId, expanded) => {
		const current = get().expandedOrchestratorIds;
		if (current.includes(orchestratorId) === expanded) return;
		const next = expanded ? [...current, orchestratorId] : current.filter((id) => id !== orchestratorId);
		try {
			window.localStorage.setItem(EXPANDED_ORCHESTRATORS_STORAGE_KEY, JSON.stringify(next));
		} catch {}
		set({ expandedOrchestratorIds: next });
	},
	orchestratorIdsWithWorkers: readStoredOrder(ORCHESTRATORS_WITH_WORKERS_STORAGE_KEY),
	noteOrchestratorWorkers: (orchestratorId) => {
		const current = get().orchestratorIdsWithWorkers;
		if (current.includes(orchestratorId)) return;
		const next = [...current, orchestratorId];
		try {
			window.localStorage.setItem(ORCHESTRATORS_WITH_WORKERS_STORAGE_KEY, JSON.stringify(next));
		} catch {}
		set({ orchestratorIdsWithWorkers: next });
	},
	setProjectOrder: (order, pendingCreatedProjectIds = []) => {
		const current = get();
		const orderChanged = current.projectOrder.length !== order.length || current.projectOrder.some((id, index) => id !== order[index]);
		const pendingChanged = current.pendingCreatedProjectIds.length !== pendingCreatedProjectIds.length || current.pendingCreatedProjectIds.some((id, index) => id !== pendingCreatedProjectIds[index]);
		if (!orderChanged && !pendingChanged) return;
		try {
			if (orderChanged) window.localStorage.setItem(PROJECT_ORDER_STORAGE_KEY, JSON.stringify(order));
			if (pendingChanged) {
				if (pendingCreatedProjectIds.length > 0) {
					window.localStorage.setItem(PENDING_CREATED_PROJECTS_STORAGE_KEY, JSON.stringify(pendingCreatedProjectIds));
				} else {
					window.localStorage.removeItem(PENDING_CREATED_PROJECTS_STORAGE_KEY);
				}
			}
		} catch {}
		set({
			projectOrder: orderChanged ? [...order] : current.projectOrder,
			pendingCreatedProjectIds: pendingChanged ? [...pendingCreatedProjectIds] : current.pendingCreatedProjectIds,
		});
	},
	hiddenProjectKeys: readStoredOrder(HIDDEN_PROJECTS_STORAGE_KEY),
	setHiddenProjectKeys: (keys) => {
		store(HIDDEN_PROJECTS_STORAGE_KEY, keys);
		set({ hiddenProjectKeys: [...keys] });
	},
	unhideProject: (key) => {
		const { hiddenProjectKeys, setHiddenProjectKeys } = get();
		if (hiddenProjectKeys.includes(key)) setHiddenProjectKeys(hiddenProjectKeys.filter((item) => item !== key));
	},
	projectFilters: readStoredFilters(),
	setProjectFilters: (filters) => {
		store(PROJECT_FILTERS_STORAGE_KEY, filters);
		set({ projectFilters: filters });
	},
	projectSort: readStoredSort(),
	setProjectSort: (sort) => {
		store(PROJECT_SORT_STORAGE_KEY, sort);
		set({ projectSort: sort });
	},
	moveProjectToTop: (projectId) => {
		const { projectOrder, pendingCreatedProjectIds, setProjectOrder, unhideProject } = get();
		unhideProject(projectId);
		setProjectOrder(
			[projectId, ...projectOrder.filter((id) => id !== projectId)],
			[projectId, ...pendingCreatedProjectIds.filter((id) => id !== projectId)],
		);
	},
	setProjectPinned: (projectId, pinned) => {
		const { pinnedProjectIds, projectOrder, setProjectOrder } = get();
		if (pinnedProjectIds.includes(projectId) === pinned) return;
		const next = pinned ? [...pinnedProjectIds, projectId] : pinnedProjectIds.filter((id) => id !== projectId);
		try {
			window.localStorage.setItem(PINNED_PROJECTS_STORAGE_KEY, JSON.stringify(next));
		} catch {}
		set({ pinnedProjectIds: next });
		// Store the order as displayed (pinned group first), then put the
		// project at the group boundary: a new pin lands at the bottom of the
		// pinned group, an unpinned project at the top of the rest.
		const others = new Set(next.filter((id) => id !== projectId));
		const rest = projectOrder.filter((id) => id !== projectId);
		const pinnedRest = rest.filter((id) => others.has(id));
		const unpinnedRest = rest.filter((id) => !others.has(id));
		setProjectOrder([...pinnedRest, projectId, ...unpinnedRest], get().pendingCreatedProjectIds);
	},
	reconcileProjectOrder: (projectIds) => {
		const { projectOrder, pendingCreatedProjectIds, setProjectOrder } = get();
		const knownIds = new Set(projectOrder);
		const visibleIds = new Set(projectIds);
		const pendingIds = new Set(pendingCreatedProjectIds);
		const newIds = projectIds.filter((id) => !knownIds.has(id));
		const pendingBoundary = projectOrder.reduce((boundary, id, index) => pendingIds.has(id) ? index + 1 : boundary, 0);
		setProjectOrder(
			[
				...projectOrder.slice(0, pendingBoundary),
				...newIds,
				...projectOrder.slice(pendingBoundary),
			],
			pendingCreatedProjectIds.filter((id) => !visibleIds.has(id)),
		);
	},
	setSessionOrder: (projectKey, order) =>
		set((state) => {
			const current = state.sessionOrders[projectKey];
			if (current && current.length === order.length && current.every((id, index) => id === order[index])) return state;
			return { sessionOrders: { ...state.sessionOrders, [projectKey]: [...order] } };
		}),
	clearSessionOrder: (projectKey) =>
		set((state) => {
			if (!(projectKey in state.sessionOrders)) return state;
			const { [projectKey]: _removed, ...rest } = state.sessionOrders;
			return { sessionOrders: rest };
		}),
}));
