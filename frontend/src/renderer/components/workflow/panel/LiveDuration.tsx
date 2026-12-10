import { useRef } from "react";
import { useLiveNow } from "../../../hooks/useLiveClock";
import { formatClock } from "../../../lib/format-clock";

/**
 * A duration that counts up on the shared 1 s clock: `baseSeconds` as the server reported it at `since`
 * (when the snapshot was received, so clock skew with the daemon never matters), plus one second per second
 * times `deltaPerSecond`. A rate of 0 renders a still value and subscribes to nothing.
 */
export function LiveDuration({ baseSeconds, deltaPerSecond, since, className }: { baseSeconds: number; deltaPerSecond: number; since?: number; className?: string }) {
	const mounted = useRef(Date.now());
	const running = deltaPerSecond > 0;
	const now = useLiveNow(running);
	const elapsed = running ? Math.max(0, now - (since ?? mounted.current)) / 1000 : 0;
	return (
		<span aria-live="off" className={className ?? "tabular-nums"} data-live={running ? "true" : "false"}>
			{formatClock(baseSeconds + elapsed * deltaPerSecond)}
		</span>
	);
}
