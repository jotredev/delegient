// The renderer the Playwright suite runs against: built once, then served.
//
// Every test opens a new browser context with an empty cache. On the Vite dev
// server that meant one request per source module, about 1,400 per page, so on a
// slow machine the first screen took longer than an assertion waits (#145).
// Bundled, the same page takes about 110 requests.
//
// It stays a development build (React's development checks, import.meta.env.DEV,
// no CSP), so the specs see the same app `dev:web` serves.
import { cpSync, globSync } from "node:fs";
import { dirname, join, resolve, sep } from "node:path";
import { fileURLToPath } from "node:url";
import { parseArgs } from "node:util";

// Set before Vite is imported: it reads NODE_ENV to choose React's build.
process.env.NODE_ENV = "development";
process.env.VITE_NO_ELECTRON = "1";

const { build, loadConfigFromFile, mergeConfig, preview } = await import("vite");

const root = resolve(dirname(fileURLToPath(import.meta.url)), "../..");
process.chdir(root);
const { values } = parseArgs({ options: { port: { type: "string" } } });
const port = Number(values.port);

// One directory per port, so two suites on one checkout do not share files.
const outDir = join(root, `node_modules/.cache/e2e-renderer-${port}`);

// Source modules that specs import by URL to reach the app's own instance, as
// the dev server allows. Each gets an entry that re-exports the bundled module;
// a spec that imports one not listed here fails on that import.
const specModules = ["src/renderer/stores/keybindings-store.ts", "src/renderer/lib/query-client.ts"];
const entryName = (path) => `spec-modules/${path.replace(/\.ts$/, "")}`;
// Harness pages that specs open by URL.
const harnesses = globSync("e2e/**/*.html", { cwd: root }).map((path) => path.split(sep).join("/"));
// Files that harnesses name by URL, served as they are.
const staticFiles = ["src/renderer/assets", "e2e/media-preview/clip.webm"];
const sourceUrls = {
	name: "e2e-source-urls",
	configurePreviewServer(server) {
		server.middlewares.use((request, _response, next) => {
			const path = new URL(request.url, "http://localhost").pathname.slice(1);
			if (specModules.includes(path)) request.url = `/${entryName(path)}.js`;
			next();
		});
	},
};

const loaded = await loadConfigFromFile(
	{ command: "build", mode: "development" },
	join(root, "vite.renderer.config.ts"),
);
if (!loaded) throw new Error("Renderer configuration did not load");

const config = mergeConfig(
	{
		...loaded.config,
		// The dev server runs without a CSP; the packaged one would block the fakes.
		plugins: loaded.config.plugins.filter((plugin) => plugin?.name !== "inject-csp-meta"),
		build: { ...loaded.config.build, rollupOptions: {} },
	},
	{
		configFile: false,
		root,
		mode: "development",
		logLevel: "warn",
		plugins: [sourceUrls],
		build: {
			outDir,
			emptyOutDir: true,
			minify: true,
			sourcemap: false,
			reportCompressedSize: false,
			chunkSizeWarningLimit: Number.POSITIVE_INFINITY,
			rollupOptions: {
				preserveEntrySignatures: "exports-only",
				input: Object.fromEntries([
					["index", "index.html"],
					...harnesses.map((path) => [path.replace(/\.html$/, ""), path]),
					...specModules.map((path) => [entryName(path), path]),
				].map(([name, path]) => [name, join(root, path)])),
				output: {
					entryFileNames: (chunk) =>
						chunk.name.startsWith("spec-modules/") ? "[name].js" : "assets/[name]-[hash].js",
				},
			},
		},
	},
);

await build(config);
for (const path of staticFiles) cpSync(join(root, path), join(outDir, path), { recursive: true });
const server = await preview({ ...config, preview: { host: "127.0.0.1", port, strictPort: true } });
server.printUrls();
