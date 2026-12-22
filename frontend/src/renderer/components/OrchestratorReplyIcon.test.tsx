import { render } from "@testing-library/react";
import { appI18n } from "../i18n";
import { describe, expect, it } from "vitest";
import { OrchestratorReplyIcon, orchestratorReplyLabel } from "./OrchestratorReplyIcon";

describe("OrchestratorReplyIcon", () => {
	it("labels a waiting orchestrator so the amber dot is never the only signal", () => {
		expect(orchestratorReplyLabel("Orchestrator", "waiting", appI18n.t.bind(appI18n))).toBe("Orchestrator · Waiting for your answer");
	});

	it("draws the waiting dot in the question amber, without the working pulse", () => {
		const { container } = render(<OrchestratorReplyIcon reply="waiting" surface="sidebar" />);
		const badge = container.querySelector("[data-orchestrator-reply='waiting']")!;
		expect(badge).toHaveClass("bg-status-in-review");
		expect(badge).not.toHaveClass("animate-status-pulse");
	});
});
