import { isCloudFlagOn, parseCloudFlag } from "../../../shared/cloud/cloud-flag";

/**
 * Delegient Cloud switch for the phone (build time).
 *
 * Cloud is OFF unless the build sets EXPO_PUBLIC_DELEGIENT_CLOUD=on AND points
 * at its own control plane with EXPO_PUBLIC_DELEGIENT_CLOUD_API_BASE_URL (alias
 * EXPO_PUBLIC_AO_CLOUD_API_BASE_URL). No address of the original product is a
 * default: "on" without an address leaves Cloud off.
 *
 * Expo inlines only literal `process.env.EXPO_PUBLIC_X` reads, so each is
 * spelled out here.
 */
function clean(value: string | undefined): string {
	return (value ?? "").trim();
}

export const CLOUD_API_BASE_URL_CONFIGURED = clean(
	process.env.EXPO_PUBLIC_DELEGIENT_CLOUD_API_BASE_URL || process.env.EXPO_PUBLIC_AO_CLOUD_API_BASE_URL,
).replace(/\/+$/, "");
/** The sign-in provider's client id and the HTTPS page that returns to ao-app://callback; both from the build. */
export const CLOUD_CLIENT_ID = clean(process.env.EXPO_PUBLIC_DELEGIENT_CLOUD_CLIENT_ID);
export const CLOUD_REDIRECT_URI = clean(process.env.EXPO_PUBLIC_DELEGIENT_CLOUD_REDIRECT_URI);
/** The artifact viewer origin of this Cloud, if any. */
export const CLOUD_ARTIFACT_VIEWER_ORIGIN = clean(process.env.EXPO_PUBLIC_DELEGIENT_CLOUD_ARTIFACT_VIEWER_ORIGIN || process.env.EXPO_PUBLIC_AO_ARTIFACT_VIEWER_ORIGIN);

/** Whether Cloud is on in this build and has a server to talk to. When false, nothing Cloud shows or touches the network. */
export function isCloudEnabled(
	raw: string | undefined = process.env.EXPO_PUBLIC_DELEGIENT_CLOUD,
	baseUrl: string = CLOUD_API_BASE_URL_CONFIGURED,
): boolean {
	return isCloudFlagOn(parseCloudFlag(raw, "EXPO_PUBLIC_DELEGIENT_CLOUD")) && baseUrl !== "";
}

export const CLOUD_ENABLED = isCloudEnabled();
/** Signing in also needs a client id and a return page from the build. */
export const CLOUD_SIGN_IN_ENABLED = CLOUD_ENABLED && CLOUD_CLIENT_ID !== "" && CLOUD_REDIRECT_URI !== "";
