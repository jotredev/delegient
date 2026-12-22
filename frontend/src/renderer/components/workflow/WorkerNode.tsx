import type { NodeProps } from "@xyflow/react";
import { useTranslation } from "react-i18next";
import { GitBranch } from "@/components/app-icons";
import { formatTimeCompact } from "../../lib/format-time";
import { queuedEntryFor } from "../../lib/workflow-panel-model";
import { workerPillView } from "../../lib/workflow-presentation";
import { resolveAgentLine } from "../../lib/workflow-agent";
import { WorkflowAgentFooter } from "./WorkflowAgentFooter";
import { WorkflowDependencyWait } from "./WorkflowDependencyWait";
import { useWorkflowMap, type FlowNode } from "./WorkflowMapContext";
import { BranchRow, CardTitle, handlesFor, RefChip, RefChips, WorkflowNodeShell } from "./WorkflowNodeShell";
import { WorkflowStatusPill } from "./WorkflowStatusPill";

export function WorkerNode({ id, data }: NodeProps<FlowNode>) {
	const { t } = useTranslation();
	const { orientation, now, select, agentDefaults, tabStopId, queue } = useWorkflowMap();
	if (data.kind !== "worker") return null;
	const { node, waitingOn, returned } = data;
	const view = workerPillView(node);
	const started = node.state !== "waiting_deps" && node.state !== "queued";
	const isE2E = node.kind === "e2e";
	const live = view.tone === "working";
	// A dependency wait already shows in its chips; only a missing place is said here.
	const queued = queuedEntryFor(node, queue);
	const noPlace = queued?.reason === "capacity" && queued.limit !== null ? queued : null;
	return (
		<WorkflowNodeShell
			body={
				<>
					<CardTitle number={node.subIssue.number}>{node.subIssue.title}</CardTitle>
					{node.branch ? (
						<BranchRow>
							<GitBranch aria-hidden="true" className="size-3.5 shrink-0" />
							<span className="truncate">{node.branch}</span>
						</BranchRow>
					) : null}
					{node.pr || isE2E || started ? (
						<RefChips>
							{node.pr ? <RefChip>{t("workflow.worker.pr", { number: node.pr.number })}</RefChip> : !isE2E ? <RefChip>{t("workflow.worker.noPr")}</RefChip> : null}
							{isE2E ? <RefChip>{t("workflow.worker.onlyTests")}</RefChip> : null}
						</RefChips>
					) : null}
					{noPlace ? <div className="text-xs text-muted-foreground">{t("workflow.queue.capacity", { active: noPlace.active, limit: noPlace.limit })}</div> : null}
					<WorkflowDependencyWait chips={waitingOn} onOpen={(mapId) => select({ nodeId: mapId })} tabbable={tabStopId === id} />
					{returned ? <div className="text-xs text-(--sb-coral)">{t("workflow.worker.changesRequested")}</div> : null}
					{/* Only while the worker waits on the orchestrator: an active worker already moved on. */}
					{node.pendingReport && node.displayStatus === "Needs orchestrator" ? (
						<div
							className="truncate text-xs text-muted-foreground"
							data-workflow-pending-report=""
							title={t("workflow.worker.pendingReport", { note: node.pendingReport.note })}
						>
							{t("workflow.worker.pendingReport", { note: node.pendingReport.note })}
						</div>
					) : null}
					{live ? (
						<div aria-hidden="true" className="wf-progress relative mt-1 h-[3px] overflow-hidden rounded-full bg-(--sb-chip)">
							<i className="absolute inset-y-0 left-0 w-[42%] rounded-full bg-(--sb-blue)" />
						</div>
					) : null}
				</>
			}
			footer={
				<WorkflowAgentFooter
					id={id}
					letter="W"
					role={t("workflow.role.worker")}
					spec={resolveAgentLine({ agent: node.agent, model: node.model, effort: node.effort }, agentDefaults.worker)}
				/>
			}
			handles={handlesFor("worker", orientation, { returnHandle: returned ? "in" : undefined })}
			id={id}
			kind="worker"
			needsYou={view.tone === "needs-you"}
			label={`#${node.subIssue.number} ${node.subIssue.title}, ${t(view.labelKey)}`}
			top={
				<>
					<WorkflowStatusPill label={t(view.labelKey)} view={view} />
					{started ? (
						<span className="ml-auto whitespace-nowrap text-xs tabular-nums text-muted-foreground">{formatTimeCompact(node.stateSince, { now })}</span>
					) : null}
				</>
			}
		/>
	);
}
