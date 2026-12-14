import { useRef } from "react";
import { useLiveNow } from "../../../hooks/useLiveClock";
import { formatClock } from "../../../lib/format-clock";

/**
 * Seconds that count up on the shared 1 s clock: `baseSeconds` as the server reported it at `since` (when the
 * snapshot was received, so clock skew with the daemon never matters) plus one second per second times `deltaPerSecond`.
 * A rate of 0 returns a still value and subscribes to nothing.
 */
export function useLiveSeconds(baseSeconds: number, deltaPerSecond: number, since?: number): number {
	const mounted = useRef(Date.now());
	const running = deltaPerSecond > 0;
	const now = useLiveNow(running);
	return baseSeconds + (running ? Math.max(0, now - (since ?? mounted.current)) / 1000 : 0) * deltaPerSecond;
}

/** A duration as a running clock ("2h 07m 09s") that ticks only while `deltaPerSecond` is above 0. */
export function LiveDuration({ baseSeconds, deltaPerSecond, since, className }: { baseSeconds: number; deltaPerSecond: number; since?: number; className?: string }) {
	const seconds = useLiveSeconds(baseSeconds, deltaPerSecond, since);
	return (
		<span aria-live="off" className={className ?? "tabular-nums"} data-live={deltaPerSecond > 0 ? "true" : "false"}>
			{formatClock(seconds)}
		</span>
	);
}
