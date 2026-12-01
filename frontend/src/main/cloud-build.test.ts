import { afterEach, describe, expect, it, vi } from "vitest";
import { cloudBuildControlPlaneUrl, cloudBuildOn, cloudDaemonEnv, registerCloudUnavailableIpc } from "./cloud-build";

afterEach(() => vi.unstubAllEnvs());

describe("the Cloud build switch in main", () => {
	it("is off when nothing is baked in (tests, plain builds)", () => {
		expect(cloudBuildOn()).toBe(false);
		expect(cloudBuildControlPlaneUrl()).toBe("");
	});

	it("is on only with the switch on and a control plane of its own", () => {
		vi.stubEnv("DELEGIENT_CLOUD_BUILD", "on");
		expect(cloudBuildOn()).toBe(false);
		vi.stubEnv("DELEGIENT_CLOUD_BUILD_CONTROL_PLANE_URL", "  https://cloud.example.test ");
		expect(cloudBuildOn()).toBe(true);
		expect(cloudBuildControlPlaneUrl()).toBe("https://cloud.example.test");
		vi.stubEnv("DELEGIENT_CLOUD_BUILD", "off");
		expect(cloudBuildOn()).toBe(false);
	});

	it("gives the daemon the switch, never the caller's own environment", () => {
		vi.stubEnv("DELEGIENT_CLOUD_OFFERING", "on");
		vi.stubEnv("DELEGIENT_CLOUD_CONTROL_PLANE_URL", "https://api.aoagents.dev");
		expect(cloudDaemonEnv()).toEqual({ DELEGIENT_CLOUD_OFFERING: "off", DELEGIENT_CLOUD_CONTROL_PLANE_URL: "" });
		vi.stubEnv("DELEGIENT_CLOUD_BUILD", "on");
		vi.stubEnv("DELEGIENT_CLOUD_BUILD_CONTROL_PLANE_URL", "https://cloud.example.test");
		expect(cloudDaemonEnv()).toEqual({ DELEGIENT_CLOUD_OFFERING: "on", DELEGIENT_CLOUD_CONTROL_PLANE_URL: "https://cloud.example.test" });
	});
});

describe("registerCloudUnavailableIpc", () => {
	function register() {
		const handlers = new Map<string, (...args: unknown[]) => unknown>();
		const listeners = new Map<string, (...args: unknown[]) => void>();
		registerCloudUnavailableIpc({
			handle: (channel, handler) => void handlers.set(channel, handler),
			on: (channel, handler) => void listeners.set(channel, handler),
		});
		return { handlers, listeners };
	}

	it("reports no account and nothing pending", async () => {
		const { handlers } = register();
		for (const channel of ["cloud:getSession", "cloud:takePendingSignIn", "cloud:takePendingShareLink", "cloud:takePendingSharedArtifact"]) {
			expect(await handlers.get(channel)?.()).toBeNull();
		}
	});

	it("refuses every action with a neutral error", () => {
		const { handlers, listeners } = register();
		for (const channel of ["cloud:signIn", "cloud:signOut", "cloudCp:request", "cloudCp:openStream", "cloudShare:publish", "cloudArtifact:fetch", "cloud:pushFolderToRepository", "sessionShareUrls:recall"]) {
			expect(() => handlers.get(channel)?.()).toThrow("Delegient Cloud is not available");
		}
		expect([...listeners.keys()].sort()).toEqual(["cloudCp:cancelBinary", "cloudCp:closeStream"]);
	});
});
