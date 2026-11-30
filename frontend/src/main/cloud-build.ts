import { AoError } from "../../../packages/shared/telemetry/ao-error";
// The Delegient Cloud switch as the main process sees it (the shared contract
// is packages/shared/cloud/cloud-flag.ts). vite.main.config.ts bakes
// DELEGIENT_CLOUD_BUILD ("on" | "off") and the build's own control plane URL
// into the main bundle. Anything else, including an unbaked test run, is off.
//
// Cloud is on only when the build says "on" AND names a control plane of its
// own: Delegient has no Cloud server yet, and no URL of the original product
// is ever used as a default.

const UNAVAILABLE = "Delegient Cloud is not available";

/** The control plane URL this build was made for; empty when there is none. */
export function cloudBuildControlPlaneUrl(): string {
	return (process.env.DELEGIENT_CLOUD_BUILD_CONTROL_PLANE_URL ?? "").trim();
}

/** Whether this build offers Delegient Cloud. Off unless it is on and has a control plane. */
export function cloudBuildOn(): boolean {
	return process.env.DELEGIENT_CLOUD_BUILD === "on" && cloudBuildControlPlaneUrl() !== "";
}

/** The environment the app gives the daemon it starts, from the switch (never from the caller's own). */
export function cloudDaemonEnv(): { DELEGIENT_CLOUD_OFFERING: "on" | "off"; DELEGIENT_CLOUD_CONTROL_PLANE_URL: string } {
	return cloudBuildOn()
		? { DELEGIENT_CLOUD_OFFERING: "on", DELEGIENT_CLOUD_CONTROL_PLANE_URL: cloudBuildControlPlaneUrl() }
		: { DELEGIENT_CLOUD_OFFERING: "off", DELEGIENT_CLOUD_CONTROL_PLANE_URL: "" };
}

type IpcLike = {
	handle(channel: string, handler: (...args: any[]) => unknown): void;
	on(channel: string, handler: (...args: any[]) => void): void;
};

// Every channel the Cloud features answer on. With Cloud off the renderer's
// bridge still exists, but each call ends here: no network, no account.
const CLOUD_HANDLE_CHANNELS = [
	"cloud:signIn", "cloud:signOut", "cloud:cancelProviderAuth", "cloud:connectProviderAuth",
	"cloud:localAuthAvailable", "cloud:localRegister", "cloud:localLogin",
	"cloud:pushFolderToRepository", "cloud:previewFolderUpload",
	"cloudCp:request", "cloudCp:requestBinary", "cloudCp:openStream", "cloudCp:agentBrowserUrl",
	"cloudShare:inspect", "cloudShare:available", "cloudShare:list", "cloudShare:hostLinks", "cloudShare:publish",
	"cloudShare:cancel", "cloudShare:unpublish", "cloudShare:setAccess", "cloudShare:grants", "cloudShare:invite", "cloudShare:removeGrant",
	"cloudArtifact:fetch", "cloudArtifact:openFolder",
	"sessionShareUrls:remember", "sessionShareUrls:recall", "sessionShareUrls:forget",
] as const;

const CLOUD_SEND_CHANNELS = ["cloudCp:cancelBinary", "cloudCp:closeStream"] as const;

/**
 * Answers every Cloud channel with a neutral result and touches no network:
 * no session, nothing pending, and an error for anything that would act.
 */
export function registerCloudUnavailableIpc(ipcMain: IpcLike): void {
	for (const channel of CLOUD_HANDLE_CHANNELS) {
		ipcMain.handle(channel, () => {
			throw new AoError("CLOUD_UNAVAILABLE", UNAVAILABLE);
		});
	}
	for (const channel of CLOUD_SEND_CHANNELS) ipcMain.on(channel, () => undefined);
	ipcMain.handle("cloud:getSession", () => null);
	ipcMain.handle("cloud:takePendingSignIn", () => null);
	ipcMain.handle("cloud:takePendingShareLink", () => null);
	ipcMain.handle("cloud:takePendingSharedArtifact", () => null);
	ipcMain.handle("cloud:openSharedArtifactWindow", () => undefined);
}
