import type { NodeProps } from "@xyflow/react";
import { useId } from "react";
import { useTranslation } from "react-i18next";
import { Check, GitBranch } from "@/components/app-icons";
import { formatTimeCompact } from "../../lib/format-time";
import { queuedEntryFor } from "../../lib/workflow-panel-model";
import { workerNextStep, workerPillView } from "../../lib/workflow-presentation";
import { resolveAgentLine } from "../../lib/workflow-agent";
import { WorkflowAgentFooter } from "./WorkflowAgentFooter";
import { WorkflowDependencyWait } from "./WorkflowDependencyWait";
import { WorkflowNextStep } from "./WorkflowNextStep";
import { useWorkflowMap, type FlowNode } from "./WorkflowMapContext";
import { BranchRow, CardTitle, handlesFor, RefChip, RefChips, WorkflowNodeShell } from "./WorkflowNodeShell";
import { WorkflowStatusPill } from "./WorkflowStatusPill";

export function WorkerNode({ id, data }: NodeProps<FlowNode>) {
	const { t, i18n } = useTranslation();
	const nextId = useId();
	const { orientation, now, select, agentDefaults, tabStopId, queue } = useWorkflowMap();
	if (data.kind !== "worker") return null;
	const { node, waitingOn, returned } = data;
	const view = workerPillView(node);
	const started = node.state !== "waiting_deps" && node.state !== "queued";
	const isE2E = node.kind === "e2e";
	const live = view.tone === "working";
	const queued = queuedEntryFor(node, queue);
	const noPlace = queued?.reason === "capacity" && queued.limit !== null ? { active: queued.active, limit: queued.limit } : null;
	const next = workerNextStep(node, node.reviewer ?? null, { pendingIssues: waitingOn.filter((chip) => !chip.integrated).map((chip) => chip.number), noPlace });
	const nextText = next
		? t(next.key, {
				...next.values,
				issues: new Intl.ListFormat(i18n.language, { style: "long", type: "conjunction" }).format((next.issues ?? []).map((number) => `#${number}`)),
			})
		: "";
	// «Integrated» alone does not say where: the tooltip names the branch the sub-PR landed in.
	const integrated = view.tone === "merged";
	const integratedTip = node.state === "integrated" && node.pr?.targetBranch ? t("workflow.worker.integratedIn", { branch: node.pr.targetBranch }) : undefined;
	// Waiting on the orchestrator, the line carries the worker's question as its tooltip.
	const nextTip = node.displayStatus === "Needs orchestrator" ? node.pendingReport?.note : undefined;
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
							{node.state === "integrated" && !integrated ? (
								<span className="wf-pill wf-tone-merged inline-flex items-center gap-1 rounded-md px-1.5 py-px text-xs" data-workflow-integrated="" title={integratedTip}>
									<Check aria-hidden="true" className="size-3" />
									{t("workflow.state.integrated")}
								</span>
							) : null}
						</RefChips>
					) : null}
					<WorkflowDependencyWait chips={waitingOn} onOpen={(mapId) => select({ nodeId: mapId })} tabbable={tabStopId === id} />
					{next ? <WorkflowNextStep id={nextId} onOpen={() => select({ nodeId: id })} text={nextText} tip={nextTip} tone={next.tone} /> : null}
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
			describedBy={next ? nextId : undefined}
			id={id}
			kind="worker"
			needsYou={view.needsYou}
			label={`#${node.subIssue.number} ${node.subIssue.title}, ${t(view.labelKey)}`}
			top={
				<>
					<WorkflowStatusPill label={t(view.labelKey)} tip={integrated ? integratedTip : undefined} view={view} />
					{started ? (
						<span className="ml-auto shrink-0 whitespace-nowrap text-xs tabular-nums text-muted-foreground">{formatTimeCompact(node.stateSince, { now })}</span>
					) : null}
				</>
			}
		/>
	);
}
