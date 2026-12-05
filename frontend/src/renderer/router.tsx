import { createHashHistory, createRouter } from "@tanstack/react-router";
import type { QueryClient } from "@tanstack/react-query";
import { StartupCurtainHost } from "./components/StartupCurtain";
import { dismissHoverCards } from "./components/ui/hover-card";
import { routeTree } from "./routeTree.gen";
import { reportRouteError } from "./components/RouteErrorCapture";

// Hash history is required for Electron's file:// renderer origin — browser
// history would break on hard reload since there is no server to serve paths.
export function createAppRouter(queryClient: QueryClient) {
	const router = createRouter({
		history: createHashHistory(),
		routeTree,
		context: { queryClient },
		defaultOnCatch: reportRouteError,
		defaultPreload: "intent",
		InnerWrap: StartupCurtainHost,
		defaultPendingMs: 0,
		// The router's default keeps a shown pending component up for at least
		// 500ms. With pendingMs 0 it always shows, so every launch and reload
		// held the startup screen for half a second after the data had arrived.
		defaultPendingMinMs: 0,
		// Always re-run loaders when a route is preloaded or visited so React
		// Query's cache is the single source of truth for staleness.
		defaultPreloadStaleTime: 0,
		scrollRestoration: true,
	});
	// A hover card describes something on the page being left. A chat kept alive
	// for switching back stays mounted, so its cards would otherwise stay up.
	router.subscribe("onBeforeNavigate", ({ pathChanged }) => {
		if (pathChanged) dismissHoverCards();
	});
	return router;
}
