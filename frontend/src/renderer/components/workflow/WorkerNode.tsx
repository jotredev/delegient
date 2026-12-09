import type { NodeProps } from "@xyflow/react";
import { agentLabel } from "@aoagents/product-ui";
import { useTranslation } from "react-i18next";
import { GitBranch } from "@/components/app-icons";
import { formatTimeCompact } from "../../lib/format-time";
import { workerStateView } from "../../lib/workflow-presentation";
import { AgentAvatar } from "../AgentAvatar";
import { WorkflowDependencyWait } from "./WorkflowDependencyWait";
import { useWorkflowMap, type FlowNode } from "./WorkflowMapContext";
import { BranchRow, CardTitle, handlesFor, LetterAvatar, RefChip, RefChips, WorkflowNodeShell } from "./WorkflowNodeShell";
import { WorkflowStatusPill } from "./WorkflowStatusPill";

export function WorkerNode({ id, data }: NodeProps<FlowNode>) {
	const { t } = useTranslation();
	const { orientation, now, select } = useWorkflowMap();
	if (data.kind !== "worker") return null;
	const { node, waitingOn, returned } = data;
	const view = workerStateView(node.state);
	const started = node.state !== "waiting_deps" && node.state !== "queued";
	const isE2E = node.kind === "e2e";
	const live = node.state === "working" || node.state === "fixing";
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
					<WorkflowDependencyWait chips={waitingOn} onOpen={(mapId) => select({ nodeId: mapId })} />
					{returned ? <div className="text-xs text-(--sb-coral)">{t("workflow.worker.changesRequested")}</div> : null}
					{live ? (
						<div aria-hidden="true" className="wf-progress relative mt-1 h-[3px] overflow-hidden rounded-full bg-(--sb-chip)">
							<i className="absolute inset-y-0 left-0 w-[42%] rounded-full bg-(--sb-blue)" />
						</div>
					) : null}
				</>
			}
			footer={
				<>
					{node.agent ? <AgentAvatar className="size-[18px]" decorative provider={node.agent} /> : <LetterAvatar letter="W" />}
					<span className="truncate">
						<span className="font-medium text-foreground">{t("workflow.role.worker")}</span>
						{node.agent ? ` · ${agentLabel(node.agent)}` : null}
					</span>
				</>
			}
			handles={handlesFor("worker", orientation, { returnHandle: returned ? "in" : undefined })}
			id={id}
			kind="worker"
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
