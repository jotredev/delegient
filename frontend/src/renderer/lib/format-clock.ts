import { appI18n } from "../i18n";

const DAY_MS = 86_400_000;

const dayOf = (ms: number) => Math.floor((ms - new Date(ms).getTimezoneOffset() * 60_000) / DAY_MS);

/**
 * A moment as a clock time with seconds, in the app's language ("14:35:12"). A moment from another
 * day also carries its short date, so a timeline that spans midnight stays readable.
 */
export function formatClockTime(iso: string, { now = Date.now(), locale = appI18n.language }: { now?: number; locale?: string } = {}): string {
	const ms = Date.parse(iso);
	if (!Number.isFinite(ms)) return "";
	const time = new Intl.DateTimeFormat(locale, { hour: "2-digit", minute: "2-digit", second: "2-digit" }).format(ms);
	if (dayOf(ms) === dayOf(now)) return time;
	return `${new Intl.DateTimeFormat(locale, { day: "numeric", month: "short" }).format(ms)} ${time}`;
}

const unit = (locale: string, name: "hour" | "minute" | "second" | "millisecond", value: number) =>
	new Intl.NumberFormat(locale, { style: "unit", unit: name, unitDisplay: "narrow", maximumFractionDigits: 1 }).format(value);

/** Whole seconds as hours, minutes and seconds in the app's language, never more than two units ("2h 7m", "43m 2s"). */
export function formatDurationSeconds(totalSeconds: number, locale = appI18n.language): string {
	const seconds = Math.max(0, Math.round(totalSeconds));
	const hours = Math.floor(seconds / 3600);
	const minutes = Math.floor((seconds % 3600) / 60);
	const rest = seconds % 60;
	if (hours > 0) return [unit(locale, "hour", hours), unit(locale, "minute", minutes)].join(" ");
	if (minutes > 0) return [unit(locale, "minute", minutes), unit(locale, "second", rest)].join(" ");
	return unit(locale, "second", rest);
}

/** A command's duration: milliseconds under a second, one decimal of seconds under ten, then as {@link formatDurationSeconds}. */
export function formatDurationMs(ms: number, locale = appI18n.language): string {
	const value = Math.max(0, ms);
	if (value < 1000) return unit(locale, "millisecond", Math.round(value));
	if (value < 10_000) return unit(locale, "second", Math.round(value / 100) / 10);
	return formatDurationSeconds(value / 1000, locale);
}

const pad = (locale: string, name: "minute" | "second", value: number) =>
	new Intl.NumberFormat(locale, { style: "unit", unit: name, unitDisplay: "narrow", minimumIntegerDigits: 2, maximumFractionDigits: 0 }).format(value);

/**
 * A running clock in the app's language, always at least minutes and seconds and with the smaller units padded
 * so the width barely moves while it ticks ("2 h 07 min 09 s", "43 min 02 s"). Units come from `Intl`, never from English text.
 */
export function formatClock(totalSeconds: number, locale = appI18n.language): string {
	const seconds = Math.max(0, Math.floor(totalSeconds));
	const hours = Math.floor(seconds / 3600);
	const minutes = Math.floor((seconds % 3600) / 60);
	const rest = seconds % 60;
	if (hours > 0) return [unit(locale, "hour", hours), pad(locale, "minute", minutes), pad(locale, "second", rest)].join(" ");
	return [unit(locale, "minute", minutes), pad(locale, "second", rest)].join(" ");
}

const timeOfDay = new Map<string, Intl.DateTimeFormat>();

/** A moment as hours and minutes in the app's language ("14:35"), for chart axes and tooltips. */
export function formatTimeOfDay(ms: number, locale = appI18n.language): string {
	let format = timeOfDay.get(locale);
	if (!format) {
		format = new Intl.DateTimeFormat(locale, { hour: "2-digit", minute: "2-digit" });
		timeOfDay.set(locale, format);
	}
	return format.format(ms);
}
