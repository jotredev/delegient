import { describe, expect, it, vi } from "vitest";
import { createPowerReporter } from "./power-report";

describe("createPowerReporter", () => {
	const setup = () => {
		const post = vi.fn(async (_body: Record<string, string>) => undefined);
		let now = new Date("2026-12-09T12:00:00.000Z");
		const reporter = createPowerReporter({ post, now: () => now });
		return {
			post,
			reporter,
			advance: (ms: number) => {
				now = new Date(now.getTime() + ms);
			},
		};
	};

	it("tells the daemon when the Mac goes to sleep, with the time", async () => {
		const { post, reporter } = setup();
		await reporter.suspend();
		expect(post).toHaveBeenCalledWith({ state: "suspend", at: "2026-12-09T12:00:00.000Z" });
	});

	it("tells the daemon on wake when the sleep began, so a missed suspend notice still counts", async () => {
		const { post, reporter, advance } = setup();
		await reporter.suspend();
		advance(3_600_000);
		await reporter.resume();
		expect(post).toHaveBeenLastCalledWith({ state: "resume", suspendedAt: "2026-12-09T12:00:00.000Z" });
	});

	it("reports a wake with no recorded sleep without inventing a time", async () => {
		const { post, reporter } = setup();
		await reporter.resume();
		expect(post).toHaveBeenCalledWith({ state: "resume" });
	});

	it("never throws when the daemon cannot be reached", async () => {
		const post = vi.fn(async () => {
			throw new Error("daemon down");
		});
		const reporter = createPowerReporter({ post, now: () => new Date() });
		await expect(reporter.suspend()).resolves.toBeUndefined();
		await expect(reporter.resume()).resolves.toBeUndefined();
	});
});
