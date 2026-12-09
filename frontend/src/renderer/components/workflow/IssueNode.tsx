import type { NodeProps } from "@xyflow/react";
import { useTranslation } from "react-i18next";
import { GitBranch } from "@/components/app-icons";
import { formatTimeCompact } from "../../lib/format-time";
import { planStatusView } from "../../lib/workflow-presentation";
import { useWorkflowMap, type FlowNode } from "./WorkflowMapContext";
import { BranchRow, CardTitle, handlesFor, LetterAvatar, WorkflowNodeShell } from "./WorkflowNodeShell";
import { WorkflowStatusPill } from "./WorkflowStatusPill";

export function IssueNode({ id, data }: NodeProps<FlowNode>) {
	const { t } = useTranslation();
	const { orientation, now } = useWorkflowMap();
	if (data.kind !== "issue") return null;
	const { plan } = data;
	const view = planStatusView(plan.status);
	return (
		<WorkflowNodeShell
			body={
				<>
					<CardTitle number={plan.issue.number}>{plan.issue.title}</CardTitle>
					<BranchRow>
						<GitBranch aria-hidden="true" className="size-3.5 shrink-0" />
						<span className="truncate">{plan.issue.branch}</span>
					</BranchRow>
				</>
			}
			footer={
				<>
					<LetterAvatar letter="O" />
					<span>{t("workflow.role.orchestrator")}</span>
				</>
			}
			handles={handlesFor("issue", orientation)}
			id={id}
			kind="issue"
			label={`#${plan.issue.number} ${plan.issue.title}, ${t(view.labelKey)}`}
			top={
				<>
					<WorkflowStatusPill label={t(view.labelKey)} view={view} />
					{plan.startedAt ? (
						<span className="ml-auto whitespace-nowrap text-xs tabular-nums text-muted-foreground">{formatTimeCompact(plan.startedAt, { now })}</span>
					) : null}
				</>
			}
		/>
	);
}
