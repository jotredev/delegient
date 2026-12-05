import type { ChatConfigOption, ChatModel } from "../types/conversation";

/**
 * The larger-window twin of the chat's current model, such as Claude's
 * "opus" → "opus[1m]" or "Opus 5.5" → "Opus 5.5 (1M context)", so the context
 * meter can offer to move there when the conversation is filling up.
 */
export type LongContextTarget =
	| { kind: "config"; optionId: string; value: string; size: string }
	| { kind: "model"; modelId: string; size: string };

// "[1m]" on an id or alias, "(1M context)" on a label.
const BRACKET = /\[(\d+(?:\.\d+)?[km])\]\s*$/i;
const LABEL = /\((\d+(?:\.\d+)?[km])\s+context\)\s*$/i;

function windowOf(id: string, name?: string): string | undefined {
	return (id.match(BRACKET)?.[1] ?? name?.match(LABEL)?.[1])?.toUpperCase();
}

function baseOf(id: string, name?: string): { id: string; name: string } {
	return {
		id: id.replace(BRACKET, "").trim().toLowerCase(),
		name: (name ?? "").replace(LABEL, "").trim().toLowerCase(),
	};
}

function sameModel(a: { id: string; name: string }, b: { id: string; name: string }): boolean {
	return a.id === b.id || (a.name !== "" && a.name === b.name);
}

/** The variant to move to, or nothing when the current model already has the larger window or has none. */
export function longContextTarget({
	configOptions,
	models,
	currentModel,
}: {
	configOptions?: ChatConfigOption[];
	models?: ChatModel[];
	currentModel?: string;
}): LongContextTarget | undefined {
	const option = configOptions?.find((entry) => (entry.category === "model" || entry.id === "model") && entry.type === "select");
	if (option?.currentValue) {
		const current = option.choices.find((choice) => choice.value === option.currentValue);
		if (windowOf(option.currentValue, current?.name)) return undefined;
		const base = baseOf(option.currentValue, current?.name);
		const twin = option.choices.find((choice) =>
			!choice.unavailableReason && windowOf(choice.value, choice.name) && sameModel(baseOf(choice.value, choice.name), base));
		const size = twin && windowOf(twin.value, twin.name);
		return twin && size ? { kind: "config", optionId: option.id, value: twin.value, size } : undefined;
	}
	const list = models ?? [];
	const current = list.find((model) => model.id === currentModel) ?? (currentModel ? undefined : list.find((model) => model.default));
	if (!current || windowOf(current.id, current.displayName)) return undefined;
	const base = baseOf(current.id, current.displayName);
	const twin = list.find((model) =>
		!model.unavailableReason && windowOf(model.id, model.displayName) && sameModel(baseOf(model.id, model.displayName), base));
	const size = twin && windowOf(twin.id, twin.displayName);
	return twin && size ? { kind: "model", modelId: twin.id, size } : undefined;
}
