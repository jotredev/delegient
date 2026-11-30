import { describe, expect, it } from "vitest";
import { daemonFailureHint, daemonFailureTitle } from "./daemon-failure";

describe("daemonFailureTitle", () => {
	it.each([
		{ code: "not_ready" as const, title: "Delegient daemon is not ready yet" },
		{ code: "port_unconfirmed" as const, title: "Delegient daemon is not ready yet" },
		{ code: "not_configured" as const, title: "Delegient daemon is not configured" },
		{ code: "daemon_unreachable" as const, title: "Delegient daemon is unreachable" },
		{ code: "identity_mismatch" as const, title: "Delegient daemon identity check failed" },
		{ code: "binary_missing" as const, title: "Delegient daemon binary is missing" },
		{ code: "spawn_failed" as const, title: "Delegient daemon failed to start" },
		{ code: "exited" as const, title: "Delegient daemon failed to start" },
	])("returns $title for $code", ({ code, title }) => {
		expect(daemonFailureTitle({ state: "error", code })).toBe(title);
	});
});

describe("daemonFailureHint", () => {
	it("tells someone with an installed app to reinstall when the daemon binary is missing", () => {
		const hint = daemonFailureHint({ state: "error", code: "binary_missing" });
		expect(hint).toBe("Reinstall Delegient to restore its background service.");
		expect(hint).not.toMatch(/npm|build/);
	});
});
