import type { NodeProps } from "@xyflow/react";
import { useTranslation } from "react-i18next";
import { GitBranch } from "@/components/app-icons";
import { formatTimeTerse } from "../../lib/format-time";
import { resolveAgentLine } from "../../lib/workflow-agent";
import { issuePillView } from "../../lib/workflow-presentation";
import { WorkflowAgentFooter } from "./WorkflowAgentFooter";
import { WorkflowIssueMenu } from "./WorkflowIssueMenu";
import { useWorkflowMap, type FlowNode } from "./WorkflowMapContext";
import { BranchRow, CardTitle, handlesFor, WorkflowNodeShell } from "./WorkflowNodeShell";
import { WorkflowStatusPill } from "./WorkflowStatusPill";

export function IssueNode({ id, data }: NodeProps<FlowNode>) {
	const { t } = useTranslation();
	const { orientation, now, agentDefaults, orchestratorAgent, goToChat, select, tabStopId } = useWorkflowMap();
	if (data.kind !== "issue") return null;
	const { plan } = data;
	const view = issuePillView(plan);
	// The top row only has room for the terse time; its untranslated «now» reads «1m» here.
	const terse = plan.startedAt ? formatTimeTerse(plan.startedAt, now) : null;
	const elapsed = terse === "now" ? "1m" : terse;
	return (
		<WorkflowNodeShell
			action={
				<WorkflowIssueMenu
					issueUrl={plan.issue.url}
					onGoToChat={goToChat}
					onViewRequest={() => select({ nodeId: id, section: "request" })}
					tabbable={tabStopId === id}
				/>
			}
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
				<WorkflowAgentFooter showRole
					id={id}
					letter="O"
					role={t("workflow.role.orchestrator")}
					spec={resolveAgentLine({ agent: orchestratorAgent, model: "", effort: "" }, agentDefaults.orchestrator)}
				/>
			}
			handles={handlesFor("issue", orientation)}
			id={id}
			kind="issue"
			needsYou={view.needsYou}
			label={`#${plan.issue.number} ${plan.issue.title}, ${t(view.labelKey)}`}
			top={
				<>
					<WorkflowStatusPill label={t(view.labelKey)} view={view} />
					<span className="ml-auto shrink-0 whitespace-nowrap text-xs tabular-nums text-muted-foreground">
						{elapsed}
					</span>
				</>
			}
		/>
	);
}
