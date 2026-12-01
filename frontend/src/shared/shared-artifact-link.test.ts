import { describe, expect, it } from "vitest";
import { artifactViewerOrigins, parseSharedArtifactLink, sharedArtifactAppURL, sharedArtifactLinkId, sharedArtifactURL } from "../../../packages/shared/artifacts/shared-artifact-link";

const viewer = "https://orchestrator.inc/artifact/abcdefghijklmnopqrstuvwxyz";
// There is no default viewer: tests name the one they trust.
const origins = artifactViewerOrigins("https://orchestrator.inc");
const link = `ao-app://shared-artifact?url=${encodeURIComponent(viewer)}`;

describe("published artifact links", () => {
	it("opens the exact published viewer, without any session lookup", () => {
		expect(parseSharedArtifactLink(link, origins)).toBe(viewer);
		expect(sharedArtifactAppURL(viewer, origins)).toBe(`${viewer}?inApp=1`);
		expect(sharedArtifactURL("https://orchestrator.inc/artifact/my-renamed-report", origins)).toBe("https://orchestrator.inc/artifact/my-renamed-report");
	});

	it("names the link ID of a published viewer URL, and nothing else", () => {
		expect(sharedArtifactLinkId(viewer)).toBe("abcdefghijklmnopqrstuvwxyz");
		expect(sharedArtifactLinkId("https://orchestrator.inc/artifact/x?vt=1")).toBeNull();
		expect(sharedArtifactLinkId("https://orchestrator.inc/other/abc")).toBeNull();
		expect(sharedArtifactLinkId("http://orchestrator.inc/artifact/abc")).toBeNull();
	});
	it("refuses credentials, tokens, fragments, non-HTTPS and non-artifact destinations", () => {
		for (const value of ["not a URL", viewer.replace("https:", "http:"), viewer.replace("https:", "file:"),
			viewer.replace("https://", "https://user:secret@"), `${viewer}?token=secret`, `${viewer}#fragment`,
			viewer.replace("/artifact/", "/session/"), `${viewer}/extra`, viewer.replace("abcdefghijklmnopqrstuvwxyz", "../private")]) {
			expect(sharedArtifactURL(value, origins)).toBeNull();
			expect(parseSharedArtifactLink(`ao-app://shared-artifact?url=${encodeURIComponent(value)}`, origins)).toBeNull();
		}
	});
	it("refuses ambiguous or unrelated deep links", () => {
		for (const value of [link.replace("ao-app:", "https:"), link.replace("shared-artifact?", "shared-artifact/extra?"),
			`${link}&url=${encodeURIComponent(viewer)}`, `${link}&other=x`, `${link}#fragment`, "ao-app://shared-artifact", "ao-app://callback"]) {
			expect(parseSharedArtifactLink(value, origins)).toBeNull();
		}
	});
	it("opens only the configured viewer's pages, and nothing at all when none is configured", () => {
		const evil = "https://evil.example/artifact/x";
		expect(parseSharedArtifactLink(`ao-app://shared-artifact?url=${encodeURIComponent(evil)}`, origins)).toBeNull();
		expect(sharedArtifactAppURL(evil, origins)).toBeNull();
		expect(sharedArtifactURL("https://orchestrator.inc.evil.example/artifact/x", origins)).toBeNull();
		const staging = artifactViewerOrigins("https://staging.orchestrator.inc/");
		expect(staging).toEqual(["https://staging.orchestrator.inc"]);
		expect(sharedArtifactAppURL("https://staging.orchestrator.inc/artifact/x", staging)).toBe("https://staging.orchestrator.inc/artifact/x?inApp=1");
		for (const configured of ["http://staging.example", "https://staging.example/path", "https://u:p@staging.example", "not a url", "", undefined]) {
			expect(artifactViewerOrigins(configured)).toEqual([]);
		}
		// No default viewer: with none configured even the original's pages open nothing.
		expect(sharedArtifactURL(viewer)).toBeNull();
		expect(parseSharedArtifactLink(link)).toBeNull();
		expect(sharedArtifactAppURL(viewer)).toBeNull();
		// Naming a link checks only its shape; opening it checks the origin.
		expect(sharedArtifactLinkId("https://staging.example/artifact/abc")).toBe("abc");
	});
});
