import { useTranslation } from "react-i18next";
import { useWorkerQueue } from "../../../hooks/useWorkerQueue";
import { agentLabel } from "../../../lib/agent-options";
import type { QueuedSpawn } from "../../../lib/spawn-response";
import { queuedEntryFor, type PlanNode } from "../../../lib/workflow-panel-model";
import { issueList } from "../../board/WaitingTasks";
import { PanelSection } from "./PanelSection";

/** The project's queued entry for a node, while it waits for a worker. */
export function useQueuedEntry(projectId: string | undefined, node: PlanNode): QueuedSpawn | null {
	const queue = useWorkerQueue(node.workerSessionId ? undefined : projectId);
	return queuedEntryFor(node, queue.data?.entries ?? []);
}

/** Why a queued worker has not started, its place in the queue, and what it starts with. */
export function QueuedWorkerSection({ entry }: { entry: QueuedSpawn }) {
	const { t } = useTranslation();
	const title = t("workflow.queue.title");
	const reason = entry.reason === "dependencies" && entry.waitingOn.length > 0
		? t("workflow.queue.dependencies", { issues: issueList(entry.waitingOn) })
		: entry.limit !== null
			? t("workflow.queue.capacity", { active: entry.active, limit: entry.limit })
			: null;
	const spec = [entry.planned?.agent ? agentLabel(entry.planned.agent) : "", entry.planned?.model ?? "", entry.planned?.effort ?? ""].filter(Boolean).join(" · ");
	return (
		<PanelSection aria-label={title} title={title}>
			<ul className="flex flex-col gap-1">
				{reason ? <li>{reason}</li> : null}
				<li className="text-muted-foreground">{t("workflow.queue.position", { position: entry.position })}</li>
				{spec ? <li className="text-muted-foreground">{t("workflow.queue.startsWith", { spec })}</li> : null}
			</ul>
		</PanelSection>
	);
}
