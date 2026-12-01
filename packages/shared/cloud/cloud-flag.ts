/**
 * Delegient Cloud switch.
 *
 * Cloud features (cloud sign-in, cloud projects and sessions, moving sessions
 * to the cloud, sharing sessions and artifacts, cloud automations, teams,
 * cloud agent accounts, the account-wide machine list) need a Delegient Cloud
 * server. Delegient has none yet, so Cloud is OFF unless a build opts in.
 *
 * - Desktop (build time): VITE_DELEGIENT_CLOUD
 * - Mobile (build time): EXPO_PUBLIC_DELEGIENT_CLOUD
 * - Daemon (run time): DELEGIENT_CLOUD_OFFERING plus DELEGIENT_CLOUD_CONTROL_PLANE_URL
 *   (the desktop app passes both to the daemon it starts, from this switch)
 *
 * Accepted values: "on", "off", or unset (= off). Anything else is a mistake,
 * so the build stops on it rather than guess.
 */
import { AoError } from "../telemetry/ao-error";

export type CloudFlag = "on" | "off";

export function parseCloudFlag(raw: string | undefined, name = "VITE_DELEGIENT_CLOUD"): CloudFlag {
	const value = raw?.trim().toLowerCase() ?? "";
	if (value === "" || value === "off") return "off";
	if (value === "on") return "on";
	throw new AoError("CLOUD_FLAG_INVALID", `${name} must be "on" or "off", or unset; got ${JSON.stringify(raw)}.`);
}

export function isCloudFlagOn(flag: CloudFlag): boolean {
	return flag === "on";
}
