import type { AoBridge } from "../preload";

declare global {
	interface Window {
		ao?: AoBridge;
	}

	interface ImportMetaEnv {
		readonly VITE_DELEGIENT_POSTHOG_KEY?: string;
		readonly VITE_DELEGIENT_POSTHOG_HOST?: string;
		readonly VITE_DELEGIENT_GIT_BRANCH?: string;
		readonly VITE_DELEGIENT_GIT_COMMIT?: string;
		readonly VITE_DELEGIENT_GIT_WORKTREE?: string;
		readonly VITE_DELEGIENT_GIT_DIRTY?: string;
		/** "on", "off" or "" (unset); see src/shared/teams-flag.ts. */
		readonly VITE_DELEGIENT_TEAMS?: string;
		/** DEV only: the workflow demo scenario to start on ("created", "midflight", "done" or "long"). */
		readonly VITE_WORKFLOW_DEMO?: string;
	}
}

export {};
