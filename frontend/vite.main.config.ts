import { defineConfig } from "vite";
import { sentrySourceMaps } from "./vite.sentry";
import { parseCloudFlag } from "../packages/shared/cloud/cloud-flag";

// Delegient Cloud switch (packages/shared/cloud/cloud-flag.ts): off unless the
// build sets VITE_DELEGIENT_CLOUD=on and a control plane URL of its own.
const CLOUD_FLAG = parseCloudFlag(process.env.VITE_DELEGIENT_CLOUD);
const CLOUD_CONTROL_PLANE_URL = CLOUD_FLAG === "on" ? (process.env.VITE_DELEGIENT_CLOUD_CONTROL_PLANE_URL ?? "").trim() : "";

const sentry = sentrySourceMaps();

// better-sqlite3 is a native module rebuilt for Electron by Forge. Keep it out
// of Vite's bundle so the packaged app loads the rebuilt binary from
// node_modules (the auto-unpack plugin moves that binary outside app.asar).
export default defineConfig({
	// Set only by the release build (build-artifacts.yml). Without it a packaged
	// copy never initializes Sentry (src/shared/sentry-config.ts).
	define: {
		"process.env.DELEGIENT_CLOUD_BUILD": JSON.stringify(CLOUD_FLAG),
		"process.env.DELEGIENT_CLOUD_BUILD_CONTROL_PLANE_URL": JSON.stringify(CLOUD_CONTROL_PLANE_URL),
		"process.env.DELEGIENT_PUBLISHED_BUILD": JSON.stringify(process.env.DELEGIENT_PUBLISHED_BUILD === "1" ? "1" : ""),
	},
	plugins: sentry.plugins,
	build: {
		sourcemap: sentry.sourcemap,
		rollupOptions: {
			external: ["better-sqlite3"],
		},
	},
});
