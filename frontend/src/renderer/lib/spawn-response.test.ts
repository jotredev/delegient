import { describe, expect, it } from "vitest";
import { queuedSpawn, spawnedSession } from "./spawn-response";

describe("spawn response", () => {
	it("reads the session of a started spawn", () => {
		const data = { session: { id: "p-1" }, promptBytes: 3, systemPromptBytes: 0 } as never;
		expect(spawnedSession(data)?.id).toBe("p-1");
		expect(queuedSpawn(data)).toBeUndefined();
	});

	it("reads the queued entry of a spawn that waits", () => {
		const data = { queued: { id: 7, reason: "capacity", position: 1 } } as never;
		expect(spawnedSession(data)).toBeUndefined();
		expect(queuedSpawn(data)?.id).toBe(7);
	});

	it("answers nothing without data", () => {
		expect(spawnedSession(undefined)).toBeUndefined();
		expect(queuedSpawn(undefined)).toBeUndefined();
	});
});
