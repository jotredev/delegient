import { beforeEach, describe, expect, it, vi } from "vitest";

// Delegient Cloud off, the default: no Cloud screen, no sign-in, and no request
// to the original product's servers or to any Cloud server.
const secure = vi.hoisted(() => ({ get: vi.fn(async () => null as string | null), set: vi.fn(), del: vi.fn() }));
const browser = vi.hoisted(() => ({ openAuthSessionAsync: vi.fn() }));
vi.mock("./flag", () => ({
	CLOUD_ENABLED: false, CLOUD_SIGN_IN_ENABLED: false,
	CLOUD_API_BASE_URL_CONFIGURED: "", CLOUD_CLIENT_ID: "", CLOUD_REDIRECT_URI: "", CLOUD_ARTIFACT_VIEWER_ORIGIN: "",
}));
vi.mock("expo-crypto", () => ({ getRandomBytes: () => new Uint8Array(32), digestStringAsync: async () => "x", CryptoDigestAlgorithm: { SHA256: "SHA-256" }, CryptoEncoding: { BASE64: "base64" } }));
vi.mock("expo-web-browser", () => browser);
vi.mock("expo-secure-store", () => ({ getItemAsync: secure.get, setItemAsync: secure.set, deleteItemAsync: secure.del }));
vi.mock("../disconnect", () => ({ forgetPairedHost: async () => {} }));
vi.mock("../hosts", () => ({ loadHosts: async () => [], saveHost: async () => {}, removeHost: async () => {} }));
vi.mock("expo-router", () => ({ Redirect: "Redirect" }));
vi.mock("@react-native-async-storage/async-storage", () => ({ default: { getItem: async () => null, setItem: async () => {}, removeItem: async () => {} } }));
vi.mock("../telemetry/uiUsageRegistry", async (importOriginal) => ({ ...(await importOriginal<object>()), reportOpenedBy: vi.fn() }));

import { act, create, type ReactTestRenderer } from "react-test-renderer";
import { getAccountAccessToken, loadAccount, loadPreviousAccount, signInToAccount } from "../account";
import { syncAccountHosts } from "../accountHosts";
import { ARTIFACT_VIEWER_ORIGINS, cloudArtifactViewerOrigins } from "../artifactViewer";
import { redirectSystemPath } from "../auth-callback-intent";
import { CLOUD_API_BASE_URL } from "./config";
import { cloudOnly } from "./cloudOnly";

const fetch = vi.fn();
beforeEach(() => {
	vi.clearAllMocks();
	vi.stubGlobal("fetch", fetch);
});

describe("Cloud off", () => {
	it("has no address of the original product", () => {
		expect(CLOUD_API_BASE_URL).toBe("");
		expect(ARTIFACT_VIEWER_ORIGINS).toEqual([]);
	});

	it("makes no request and reads no stored session", async () => {
		const account = { id: "user-a", email: "person@example.com" };
		await expect(loadAccount()).resolves.toBeNull();
		await expect(loadPreviousAccount()).resolves.toBeNull();
		await expect(getAccountAccessToken()).resolves.toBeNull();
		await syncAccountHosts(account);
		await expect(signInToAccount()).rejects.toThrow("Delegient Cloud is off");
		expect(fetch).not.toHaveBeenCalled();
		expect(browser.openAuthSessionAsync).not.toHaveBeenCalled();
		expect(secure.get).not.toHaveBeenCalled();
	});

	it("sends a Cloud route home", () => {
		const Screen = () => null;
		const Gated = cloudOnly(Screen);
		let tree!: ReactTestRenderer;
		act(() => { tree = create(<Gated />); });
		expect(tree.root.findByType("Redirect" as never).props.href).toBe("/");
		expect(cloudOnly(Screen, true)).toBe(Screen);
	});

	it("opens no shared artifact link", () => {
		const link = "ao-app://shared-artifact?url=https%3A%2F%2Forchestrator.inc%2Fartifact%2Fabc";
		expect(redirectSystemPath({ path: link, initial: false })).toBeNull();
		expect(redirectSystemPath({ path: link, initial: true })).toBe("/");
	});

	it("leaves pairing and local links alone", () => {
		for (const path of ["aomobile://pair?code=x", "aomobile://session/abc", "/pair"]) {
			expect(redirectSystemPath({ path, initial: false })).toBe(path);
		}
	});
});

describe("the switch", () => {
	const real = () => vi.importActual<typeof import("./flag")>("./flag");
	it("is on only with the flag and a control plane of the build's own", async () => {
		const { isCloudEnabled } = await real();
		expect(isCloudEnabled(undefined, "https://cloud.example.test")).toBe(false);
		expect(isCloudEnabled("off", "https://cloud.example.test")).toBe(false);
		expect(isCloudEnabled("on", "")).toBe(false);
		expect(isCloudEnabled("on", "https://cloud.example.test")).toBe(true);
		expect(() => isCloudEnabled("yes", "https://cloud.example.test")).toThrow();
	});

	it("never offers the original viewer as a default", () => {
		expect(cloudArtifactViewerOrigins(true, "")).toEqual([]);
		expect(cloudArtifactViewerOrigins(false, "https://viewer.example.test")).toEqual([]);
		expect(cloudArtifactViewerOrigins(true, "https://viewer.example.test")).toEqual(["https://viewer.example.test"]);
		expect(cloudArtifactViewerOrigins(true, "https://orchestrator.inc")).toEqual([]);
	});
});
