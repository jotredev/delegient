import { describe, expect, it } from "vitest";
import { longContextTarget } from "./long-context";
import type { ChatConfigOption, ChatModel } from "../types/conversation";

const option = (currentValue: string, choices: [string, string][]): ChatConfigOption => ({
	id: "model", name: "Model", category: "model", type: "select", currentValue,
	choices: choices.map(([value, name]) => ({ value, name })),
});
const model = (id: string, displayName: string, extra: Partial<ChatModel> = {}): ChatModel => ({ id, displayName, default: false, ...extra });

describe("longContextTarget", () => {
	it("finds the [1m] alias of the chat's current Claude alias", () => {
		const target = longContextTarget({ configOptions: [option("opus", [["opus", "Opus"], ["opus[1m]", "Opus (1M context)"], ["sonnet[1m]", "Sonnet (1M context)"]])] });
		expect(target).toEqual({ kind: "config", optionId: "model", value: "opus[1m]", size: "1M" });
	});

	it("offers nothing when the chat already runs the larger window", () => {
		expect(longContextTarget({ configOptions: [option("opus[1m]", [["opus", "Opus"], ["opus[1m]", "Opus (1M context)"]])] })).toBeUndefined();
	});

	it("offers nothing when the model has no larger-window twin", () => {
		expect(longContextTarget({ configOptions: [option("haiku", [["haiku", "Haiku"], ["opus[1m]", "Opus (1M context)"]])] })).toBeUndefined();
	});

	it("matches catalog models by label when ids differ", () => {
		const models = [model("claude-opus-5-5", "Opus 5.5"), model("claude-opus-5-5-1m", "Opus 5.5 (1M context)")];
		expect(longContextTarget({ models, currentModel: "claude-opus-5-5" })).toEqual({ kind: "model", modelId: "claude-opus-5-5-1m", size: "1M" });
	});

	it("skips a twin the installed agent cannot run", () => {
		const models = [model("opus", "Opus 5.5"), model("opus[1m]", "Opus 5.5 (1M context)", { unavailableReason: "Update Claude Code" })];
		expect(longContextTarget({ models, currentModel: "opus" })).toBeUndefined();
	});

	it("uses the provider default when no model is chosen yet", () => {
		const models = [model("sonnet", "Sonnet 5", { default: true }), model("sonnet[1m]", "Sonnet 5 (1M context)")];
		expect(longContextTarget({ models })).toEqual({ kind: "model", modelId: "sonnet[1m]", size: "1M" });
	});
});
