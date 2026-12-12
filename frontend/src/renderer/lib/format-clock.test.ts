import { describe, expect, it } from "vitest";
import { formatClock, formatClockTime, formatTimeOfDay, formatDurationMs, formatDurationSeconds } from "./format-clock";

describe("formatClockTime", () => {
	const local = (hour: number, minute: number, second: number, day = 9) => new Date(2026, 11, day, hour, minute, second);

	it("shows hours, minutes and seconds for a moment of the same day", () => {
		expect(formatClockTime(local(14, 35, 12).toISOString(), { now: local(18, 0, 0).getTime(), locale: "en-GB" })).toBe("14:35:12");
	});

	it("adds the short date for a moment from another day", () => {
		expect(formatClockTime(local(23, 59, 1, 8).toISOString(), { now: local(0, 5, 0).getTime(), locale: "en-GB" })).toBe("8 Dec 23:59:01");
	});

	it("returns nothing for a value that is not a date", () => {
		expect(formatClockTime("not a date")).toBe("");
	});
});

describe("durations", () => {
	it("keeps two units at most, in the language asked for", () => {
		expect(formatDurationSeconds(7629, "en")).toBe("2h 7m");
		expect(formatDurationSeconds(2582, "en")).toBe("43m 2s");
		expect(formatDurationSeconds(9, "en")).toBe("9s");
		expect(formatDurationSeconds(7629, "es")).toBe(new Intl.NumberFormat("es", { style: "unit", unit: "hour", unitDisplay: "narrow" }).format(2) + " " + new Intl.NumberFormat("es", { style: "unit", unit: "minute", unitDisplay: "narrow" }).format(7));
		expect(formatDurationSeconds(-3, "en")).toBe("0s");
	});

	it("formats a command's duration from milliseconds", () => {
		expect(formatDurationMs(420, "en")).toBe("420ms");
		expect(formatDurationMs(3140, "en")).toBe("3.1s");
		expect(formatDurationMs(38_000, "en")).toBe("38s");
		expect(formatDurationMs(300_000, "en")).toBe("5m 0s");
	});
});

describe("formatClock", () => {
	it("pads the smaller units and always shows minutes and seconds", () => {
		expect(formatClock(7629, "en")).toBe("2h 07m 09s");
		expect(formatClock(2582, "en")).toBe("43m 02s");
		expect(formatClock(0, "en")).toBe("0m 00s");
		expect(formatClock(-4, "en")).toBe("0m 00s");
	});

	it("takes its units from the locale", () => {
		expect(formatClock(7629, "es")).toBe("2h 07min 09s");
		expect(formatClock(2582.9, "es")).toBe("43min 02s");
	});
});

describe("formatTimeOfDay", () => {
	it("shows hours and minutes in the locale", () => {
		expect(formatTimeOfDay(new Date(2026, 11, 9, 14, 5).getTime(), "en-GB")).toBe("14:05");
	});
});
