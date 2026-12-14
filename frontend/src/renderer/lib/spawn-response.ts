import type { components } from "../../api/schema";

type StartedSpawn = components["schemas"]["SpawnSessionResponse"];
export type QueuedSpawn = components["schemas"]["QueuedSpawn"];
/** POST /api/v1/sessions answers 201 with the session, or 202 when the spawn waits in the project's worker queue. */
export type SpawnResult = StartedSpawn | components["schemas"]["QueuedSpawnResponse"];

/** The started session, or undefined when the spawn was queued or there is no answer. */
export function spawnedSession(data: SpawnResult | undefined): StartedSpawn["session"] | undefined {
	return data && "session" in data ? data.session : undefined;
}

/** The queued entry when the spawn waits in the project's worker queue. */
export function queuedSpawn(data: SpawnResult | undefined): QueuedSpawn | undefined {
	return data && "queued" in data ? data.queued : undefined;
}
