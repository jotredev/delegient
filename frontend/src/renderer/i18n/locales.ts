import { coerceLocale, DEFAULT_LOCALE, type AppLocale } from "../../shared/ui-locale";

export { APP_LOCALES, DEFAULT_LOCALE, FALLBACK_LOCALE, coerceLocale } from "../../shared/ui-locale";
export type { AppLocale } from "../../shared/ui-locale";

export const initialRendererLocale = import.meta.env.VITE_NO_ELECTRON === "1"
	? coerceLocale(import.meta.env.VITE_DEV_WEB_LOCALE)
	: DEFAULT_LOCALE;

/** Value for `document.documentElement.lang`. */
export function documentLang(locale: AppLocale): string {
	return locale;
}
