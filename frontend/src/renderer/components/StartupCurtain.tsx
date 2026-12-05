import { useRouterState } from "@tanstack/react-router";
import { AnimatePresence } from "motion/react";
import { createContext, useContext, useLayoutEffect, useState, useSyncExternalStore, type ReactNode } from "react";
import { useSystemRequirementsGate } from "../hooks/useSystemRequirementsGate";
import { hasTrustedApiBaseUrl, subscribeApiBaseUrl } from "../lib/api-client";
import { usesPreviewWorkspaceData } from "../lib/preview-mode";
import { DaemonStartupLoader } from "./DaemonStartupLoader";

type StartupReadiness = {
	serviceReady: boolean;
	workspaceReady: boolean;
	loading: boolean;
	failed: boolean;
};

const StartupContext = createContext<((readiness: StartupReadiness) => void) | null>(null);

export function useStartupReadiness({ serviceReady, workspaceReady, loading, failed }: StartupReadiness) {
	const update = useContext(StartupContext);
	useLayoutEffect(() => {
		update?.({ serviceReady, workspaceReady, loading, failed });
	}, [update, serviceReady, workspaceReady, loading, failed]);
}

export function StartupCurtainHost({ children }: { children: ReactNode }) {
	const [shell, setShell] = useState<StartupReadiness>();
	const connected = useSyncExternalStore(subscribeApiBaseUrl, hasTrustedApiBaseUrl);
	const waitsForAgents = useRouterState({
		select: (state) => {
			const route = state.matches.at(-1)?.routeId;
			return route === "/_shell/" || route === "/_shell/projects/$projectId";
		},
	});
	const routeFailed = useRouterState({
		select: (state) => state.matches.some((match) => match.status === "error" || match.status === "notFound" || match.globalNotFound),
	});
	const { blocked, ready } = useSystemRequirementsGate();
	const serviceReady = connected || shell?.serviceReady === true;
	const workspaceReady = shell?.workspaceReady === true;
	const show = !usesPreviewWorkspaceData && !routeFailed && !shell?.failed &&
		(shell === undefined || shell.loading || (waitsForAgents && blocked));

	// This lives above the router's pending boundary. Only the readiness
	// inputs change when the shell and the first route mount.
	return (
		<StartupContext.Provider value={setShell}>
			<AnimatePresence custom={serviceReady && workspaceReady && ready && !routeFailed && !shell?.failed}>
				{show ? <DaemonStartupLoader key="startup" serviceReady={serviceReady} workspaceReady={workspaceReady} agentsConfirmed={shell?.serviceReady === true} /> : null}
			</AnimatePresence>
			{children}
		</StartupContext.Provider>
	);
}

export function LocalStartupCurtain({ show, serviceReady, workspaceReady }: {
	show: boolean;
	serviceReady?: boolean;
	workspaceReady?: boolean;
}) {
	const managed = useContext(StartupContext);
	return !managed && show ? <DaemonStartupLoader serviceReady={serviceReady} workspaceReady={workspaceReady} /> : null;
}
