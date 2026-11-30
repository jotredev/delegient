import { Redirect } from "expo-router";
import type { ComponentType } from "react";
import { CLOUD_ENABLED } from "./flag";

/**
 * A Cloud route: with Cloud off it shows nothing and sends the person home, so
 * a stale link, a restored navigation state or a deep link never reaches a
 * Cloud screen.
 */
export function cloudOnly<Props extends object>(Screen: ComponentType<Props>, enabled: boolean = CLOUD_ENABLED): ComponentType<Props> {
	if (enabled) return Screen;
	function CloudOff() {
		return <Redirect href="/" />;
	}
	CloudOff.displayName = `CloudOff(${Screen.displayName ?? Screen.name ?? "Screen"})`;
	return CloudOff;
}
