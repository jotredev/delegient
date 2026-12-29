import { describe, expect, it } from "vitest";
import en from "../i18n/en.json";
import es from "../i18n/es.json";
import { getSessionRowIndicator, getSessionStatusDotView } from "./session-presentation";
import { getDisplayStatusPresentation } from "@aoagents/product-ui";
import { isReturned, workerNextStep, workerPillView } from "./workflow-presentation";

// A worker that ended its turn and waits on a background task must not read as
// idle anywhere: sidebar, board and workflow map all draw the same table row.
describe("Background task status", () => {
	const session = {
		activity: { state: "idle" as const, lastActivityAt: "2026-01-01T00:00:00Z" },
		displayStatus: "Background task",
		status: "changes_requested" as const,
	};
	const node = { state: "fixing" as const, displayStatus: "Background task", activeAfterIntegration: false, pr: null };

	it("spins in the sidebar instead of flagging requested changes", () => {
		expect(getSessionRowIndicator(session)).toBe("working");
		expect(getSessionStatusDotView(session).className).toBe("bg-status-working");
	});

	it("reads the same on the board and the workflow map", () => {
		const board = getDisplayStatusPresentation("Background task");
		expect(board).toMatchObject({ labelKey: "displayStatus.backgroundTask", tone: "working", spinning: true, needsYou: false });
		expect(workerPillView(node)).toMatchObject({ labelKey: board?.labelKey, tone: "working", spinning: true });
		expect(en["displayStatus.backgroundTask"]).toBe("Background task");
		expect(es["displayStatus.backgroundTask"]).toBe("Tarea en segundo plano");
	});

	it("keeps the requested changes as the next step while the worker is busy", () => {
		const reviewer = { status: "changes_requested" as const, rounds: [] };
		expect(isReturned(node, reviewer)).toBe(true);
		expect(workerNextStep(node, reviewer)?.key).toBe("workflow.next.fixComments");
		expect(workerNextStep(node, null)).toBeNull();
	});
});
