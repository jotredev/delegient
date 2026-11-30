import { ARTIFACT_VIEWER_ORIGIN, artifactViewerOrigins } from "../../shared/artifacts/shared-artifact-link";
import { CLOUD_ARTIFACT_VIEWER_ORIGIN, CLOUD_ENABLED } from "./cloud/flag";

/**
 * The artifact pages the phone opens from ao-app://shared-artifact: only this
 * build's own Cloud viewer (EXPO_PUBLIC_DELEGIENT_CLOUD_ARTIFACT_VIEWER_ORIGIN),
 * and only when Cloud is on. With Cloud off, or no viewer configured, the list
 * is empty and a link to any site opens nothing. The original product's
 * viewer is never a default.
 */
export function cloudArtifactViewerOrigins(enabled: boolean, configured: string): readonly string[] {
	if (!enabled || !configured) return [];
	return artifactViewerOrigins(configured).filter((origin) => origin !== ARTIFACT_VIEWER_ORIGIN);
}

export const ARTIFACT_VIEWER_ORIGINS = cloudArtifactViewerOrigins(CLOUD_ENABLED, CLOUD_ARTIFACT_VIEWER_ORIGIN);

/** The header's title: the host shown, when it is not a viewer (such as sign-in). */
export function artifactScreenTitle(current: string | null): string {
	try {
		const url = current ? new URL(current) : null;
		if (url && !ARTIFACT_VIEWER_ORIGINS.includes(url.origin)) return url.host;
	} catch {
		// Not a URL yet: the artifact's own title.
	}
	return "Shared artifact";
}
