import { defineConfig } from "@playwright/test";

// Overridable because 5173 is not ours alone: another worktree's
// `electron-forge start` also listens there, and with reuseExistingServer the
// suite silently runs against ITS renderer — which is built for Electron and
// fails in confusing, unrelated ways. Set DELEGIENT_E2E_PORT to run alongside one.
const port = Number(process.env.DELEGIENT_E2E_PORT ?? 5173);
// Cloud is off unless the renderer is built with it on, so the Cloud specs get
// a second renderer with the flag set; every other spec keeps Cloud off.
const cloudPort = port + 1;
const cloudSpecs = /cloud-review-persistence\.spec\.ts$/;
const perfProduction = process.env.DELEGIENT_PERF_PRODUCTION === "1";

const rendererServer = {
	// The renderer alone (VITE_NO_ELECTRON=1), with no Electron child to launch,
	// which is all the browser-based e2e suite needs. It is built rather than
	// served file by file: see e2e/support/serve-renderer.mjs.
	command: perfProduction
		? "node scripts/performance-web.mjs"
		: `node e2e/support/serve-renderer.mjs --port ${port}`,
	// Demo-page tests use English accessible names irrespective of the app default.
	env: { VITE_DEV_WEB_LOCALE: "en" },
	port,
	// The port opens only once the build is done, which a loaded runner can take
	// more than the default minute to finish.
	timeout: 180_000,
	reuseExistingServer: !process.env.CI,
};

const cloudServer = {
	command: `npm run dev:web -- --port ${cloudPort} --host 127.0.0.1`,
	env: { VITE_DEV_WEB_LOCALE: "en", VITE_DELEGIENT_CLOUD: "on", VITE_WORKOS_CLIENT_ID: "e2e-fixture" },
	port: cloudPort,
	reuseExistingServer: !process.env.CI,
};

export default defineConfig({
	testDir: "e2e",
	retries: process.env.CI ? 1 : 0,
	reporter: process.env.CI ? [["list"], ["github"]] : "list",
	use: {
		baseURL: `http://127.0.0.1:${port}`,
	},
	projects: perfProduction
		? [{ name: "renderer" }]
		: [
			{ name: "renderer", testIgnore: cloudSpecs },
			{ name: "cloud", testMatch: cloudSpecs, use: { baseURL: `http://127.0.0.1:${cloudPort}` } },
		],
	webServer: perfProduction ? rendererServer : [rendererServer, cloudServer],
});
