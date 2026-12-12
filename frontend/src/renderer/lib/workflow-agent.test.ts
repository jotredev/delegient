import { describe, expect, it } from "vitest";
import { resolveAgentLine, type AgentSpec } from "./workflow-agent";

const defaults: AgentSpec = { agent: "claude-code", model: "claude-sonnet-5-5", effort: "medium" };

describe("resolveAgentLine", () => {
	it("uses what the node reports", () => {
		expect(resolveAgentLine({ agent: "codex", model: "gpt-5.6-sol", effort: "high" }, defaults)).toEqual({
			agent: "codex",
			model: "gpt-5.6-sol",
			effort: "high",
		});
	});

	it("falls back to the configured agent, model and effort before the node has started", () => {
		expect(resolveAgentLine({ agent: "", model: "", effort: "" }, defaults)).toEqual(defaults);
	});

	it("takes the configured model only for the same agent", () => {
		expect(resolveAgentLine({ agent: "claude-code", model: "", effort: "" }, defaults)).toEqual(defaults);
		expect(resolveAgentLine({ agent: "codex", model: "", effort: "" }, defaults)).toEqual({ agent: "codex", model: "", effort: "" });
	});

	it("shows only what is known and invents nothing", () => {
		expect(resolveAgentLine({ agent: "", model: "", effort: "" }, undefined)).toEqual({ agent: "", model: "", effort: "" });
		expect(resolveAgentLine({ agent: "", model: "", effort: "" }, { agent: "claude-code", model: "", effort: "" })).toEqual({
			agent: "claude-code",
			model: "",
			effort: "",
		});
	});
});
