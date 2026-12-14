import { useTranslation } from "react-i18next";
import type { QueuedSpawn } from "../../lib/spawn-response";
import { Button } from "../ui/button";

/** "#4, #5" for the sub-issues a queued task waits for. */
export function issueList(numbers: number[]): string {
	return numbers.map((n) => `#${n}`).join(", ");
}

/** Why a queued task has not started: no free place, or the sub-issues it waits for. */
export function useQueueReason() {
	const { t } = useTranslation();
	return (entry: QueuedSpawn) => entry.reason === "dependencies" && entry.waitingOn.length > 0
		? t("board.waiting.dependencies", { issues: issueList(entry.waitingOn) })
		: t("board.waiting.capacity");
}

/** The project's tasks waiting in the worker queue, oldest first, each with why it waits. */
export function WaitingTasks({ entries, onRemove }: { entries: QueuedSpawn[]; onRemove: (id: number) => void }) {
	const { t } = useTranslation();
	const reason = useQueueReason();
	if (entries.length === 0) return null;
	return (
		<section className="sb-waiting flex flex-col gap-1" aria-labelledby="sb-waiting-title">
			<h3 id="sb-waiting-title" className="px-1 text-caption font-medium text-muted-foreground">{t("board.waiting.title")}</h3>
			<ul className="flex flex-col rounded-lg bg-(--sb-lane)">
				{entries.map((entry) => (
					<li key={entry.id} className="flex min-w-0 items-center gap-2 px-3 py-1.5 text-control">
						{entry.issueNumber ? <span className="font-mono text-muted-foreground tabular-nums">#{entry.issueNumber}</span> : null}
						<span className="min-w-0 truncate text-foreground">{entry.displayName}</span>
						<span className="ml-auto shrink-0 text-muted-foreground">{reason(entry)}</span>
						<Button type="button" size="xs" variant="quiet" onClick={() => onRemove(entry.id)}>
							{t("board.waiting.remove")}
						</Button>
					</li>
				))}
			</ul>
		</section>
	);
}
