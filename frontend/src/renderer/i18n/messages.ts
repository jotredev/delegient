import en from "./en.json";
import es from "./es.json";

// Only English is bundled into the startup graph; it is the fallback and the
// source of the key types. Other locales load on demand (instance.ts
// loadLocaleCatalog). Tests and tools that need every catalog import
// all-messages.ts, which must stay out of runtime code.

/** English is the source-of-truth catalog; keys are typed from it. */
export const enMessages = en;

/** Spanish is the default UI language, so it also ships in the startup bundle to avoid a first-paint flash in English. */
export const esStartupMessages = es;

export type MessageKey = {
	[K in keyof typeof enMessages]: typeof enMessages[K] extends string ? K : never;
}[keyof typeof enMessages];

type PluralCategory = "zero" | "one" | "two" | "few" | "many" | "other";
export type PluralMessageKey = MessageKey extends infer Key extends string
	? Key extends `${infer Base}_${PluralCategory}`
		? Base
		: never
	: never;

export type MessageCatalog = Record<MessageKey, string>;
