// @vitest-environment node
import { afterEach, describe, expect, it, vi } from "vitest";
import { ARTIFACT_SNAPSHOT_SCHEME } from "./src/shared/artifact-snapshot";
import { contentSecurityPolicy } from "./vite.renderer.config";

describe("packaged renderer CSP", () => {
	it.each(["build", "serve"] as const)("allows media from the app and loopback preview only, with Cloud off, in %s", (mode) => {
		expect(contentSecurityPolicy(mode).split("; ").filter((directive) => directive.startsWith("media-src")))
			.toEqual(["media-src 'self' blob: http://127.0.0.1:* http://*.localhost:*"]);
	});

	// A just-sent attachment's tile draws from the composer's object URL. Without
	// blob: the packaged app blocked it and the tile showed only its alt text.
	it.each(["img-src", "media-src", "connect-src"])("lets just-sent attachments load from object URLs in %s", (name) => {
		const directive = contentSecurityPolicy("build")
			.split("; ")
			.find((candidate) => candidate.startsWith(`${name} `));
		expect(directive?.split(" ")).toContain("blob:");
	});

	it("keeps images to the app, data:, blob:, loopback, https and the cached-preview scheme", () => {
		expect(contentSecurityPolicy("build").split("; ").filter((directive) => directive.startsWith("img-src")))
			.toEqual(["img-src 'self' data: blob: http://127.0.0.1:* http://*.localhost:* https: ao-artifact-preview:"]);
	});

	it("lets gallery cards load cached artifact previews, in the build and in serve mode", () => {
		// The dev app has no CSP at all, so only this test notices the scheme being dropped.
		for (const mode of ["build", "serve"] as const) {
			const imgSrc = contentSecurityPolicy(mode).split("; ").find((directive) => directive.startsWith("img-src "));
			expect(imgSrc?.split(" ")).toContain(`${ARTIFACT_SNAPSHOT_SCHEME}:`);
		}
	});

	it("frames agent renders from the loopback daemon, and names no Cloud origin with Cloud off", () => {
		const frameSrc = contentSecurityPolicy("build")
			.split("; ")
			.filter((directive) => directive.startsWith("frame-src"));
		expect(frameSrc).toEqual([
			"frame-src 'self' http://127.0.0.1:* http://*.localhost:*",
		]);
	});

	it("lists no control-plane or share-content origin anywhere with Cloud off", () => {
		for (const mode of ["build", "serve"] as const) {
			const policy = contentSecurityPolicy(mode);
			expect(policy).not.toMatch(/aoagents|orchestrator|wss:/);
		}
	});

	it("lets chat image copy and save fetch data: images", () => {
		const connectSrc = contentSecurityPolicy("build")
			.split("; ")
			.find((directive) => directive.startsWith("connect-src"));
		expect(connectSrc?.split(" ")).toContain("data:");
	});
});

describe("VITE_DELEGIENT_TEAMS at build time", () => {
	afterEach(() => {
		vi.unstubAllEnvs();
		vi.resetModules();
	});

	const loadConfig = async () => (await import("./vite.renderer.config")).default as { define?: Record<string, string> };

	it.each([
		[undefined, ""],
		["", ""],
		["on", "on"],
		[" ON ", "on"],
		["off", "off"],
	])("bakes %j into the renderer as %j", async (raw, baked) => {
		vi.resetModules();
		if (raw === undefined) vi.stubEnv("VITE_DELEGIENT_TEAMS", undefined as unknown as string);
		else vi.stubEnv("VITE_DELEGIENT_TEAMS", raw);
		expect((await loadConfig()).define?.["import.meta.env.VITE_DELEGIENT_TEAMS"]).toBe(JSON.stringify(baked));
	});

	it("stops the build on any other value", async () => {
		vi.resetModules();
		vi.stubEnv("VITE_DELEGIENT_TEAMS", "true");
		await expect(loadConfig()).rejects.toThrow(/VITE_DELEGIENT_TEAMS must be "on" or "off"/);
	});
});

describe("the CSP of a build that offers Delegient Cloud", () => {
	afterEach(() => {
		vi.unstubAllEnvs();
		vi.resetModules();
	});

	async function policy(env: Record<string, string>) {
		vi.resetModules();
		vi.stubEnv("VITE_DELEGIENT_CLOUD", "");
		vi.stubEnv("VITE_DELEGIENT_CLOUD_CONTROL_PLANE_URL", "");
		vi.stubEnv("VITE_DELEGIENT_CLOUD_SHARE_CONTENT_ORIGINS", "");
		vi.stubEnv("DELEGIENT_CLOUD_CONTROL_PLANE_URL", "");
		for (const [name, value] of Object.entries(env)) vi.stubEnv(name, value);
		return (await import("./vite.renderer.config")).contentSecurityPolicy("build").split("; ");
	}

	it("allows its own control plane, and nothing of the original product", async () => {
		const directives = await policy({ VITE_DELEGIENT_CLOUD: "on", VITE_DELEGIENT_CLOUD_CONTROL_PLANE_URL: "https://cloud.example.test/base" });
		expect(directives.find((d) => d.startsWith("frame-src"))).toBe("frame-src 'self' http://127.0.0.1:* http://*.localhost:* https://cloud.example.test");
		expect(directives.find((d) => d.startsWith("media-src"))).toContain("https://cloud.example.test");
		expect(directives.find((d) => d.startsWith("connect-src"))).toContain("wss://cloud.example.test");
		expect(directives.join("; ")).not.toMatch(/aoagents|orchestrator/);
	});

	it("allows the share content origins it names", async () => {
		const directives = await policy({
			VITE_DELEGIENT_CLOUD: "on",
			VITE_DELEGIENT_CLOUD_CONTROL_PLANE_URL: "https://cloud.example.test",
			VITE_DELEGIENT_CLOUD_SHARE_CONTENT_ORIGINS: "https://*.files.example.test, http://insecure.example.test",
		});
		expect(directives.find((d) => d.startsWith("frame-src"))).toContain("https://*.files.example.test");
		expect(directives.join("; ")).not.toContain("insecure.example.test");
	});

	it("stays off when the switch is on but no control plane is named", async () => {
		const directives = await policy({ VITE_DELEGIENT_CLOUD: "on", VITE_DELEGIENT_CLOUD_SHARE_CONTENT_ORIGINS: "https://*.files.example.test" });
		expect(directives.join("; ")).not.toMatch(/example\.test|wss:/);
	});
});
