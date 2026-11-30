import { sentryVitePlugin } from "@sentry/vite-plugin";
import type { PluginOption } from "vite";

// Release builds (DELEGIENT_PUBLISHED_BUILD=1, set by build-artifacts.yml) emit hidden
// source maps and stamp each bundle with a Sentry debug ID, so desktop error
// frames map back to source. The maps are uploaded, never shipped: forge.config.ts
// leaves every .map out of the package. This runs only when SENTRY_ORG,
// SENTRY_PROJECT and SENTRY_AUTH_TOKEN are all set (your own Sentry account);
// otherwise no maps and no debug IDs are produced.
export function sentrySourceMaps(env: NodeJS.ProcessEnv = process.env): { sourcemap: "hidden" | false; plugins: PluginOption[] } {
	if (env.DELEGIENT_PUBLISHED_BUILD !== "1") return { sourcemap: false, plugins: [] };
	// Source maps are uploaded to the project's own Sentry account only. With no
	// org, project and token configured there is nothing to upload to, so emit
	// no maps and no debug IDs.
	const org = env.SENTRY_ORG?.trim();
	const project = env.SENTRY_PROJECT?.trim();
	const authToken = env.SENTRY_AUTH_TOKEN?.trim() || undefined;
	if (!org || !project || !authToken) return { sourcemap: false, plugins: [] };
	return {
		sourcemap: "hidden",
		plugins: [
			sentryVitePlugin({
				org,
				project,
				authToken,
				telemetry: false,
				// Electron main sets the release; only debug IDs are needed here.
				release: { inject: false, create: false },
				sourcemaps: { disable: false },
			}),
		],
	};
}
