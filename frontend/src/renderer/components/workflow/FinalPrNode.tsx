import type { NodeProps } from "@xyflow/react";
import { useTranslation } from "react-i18next";
import { GitBranch } from "@/components/app-icons";
import type { MessageKey } from "../../i18n/messages";
import type { StateView } from "../../lib/workflow-presentation";
import { useWorkflowMap, type FlowNode } from "./WorkflowMapContext";
import { BranchRow, CardTitle, handlesFor, LetterAvatar, RefChip, RefChips, WorkflowNodeShell } from "./WorkflowNodeShell";
import { WorkflowStatusPill } from "./WorkflowStatusPill";

const finalViews: Record<"" | "draft" | "open" | "merged" | "closed", { view: Pick<StateView, "tone" | "glyph">; key: MessageKey }> = {
	"": { view: { tone: "idle", glyph: "pr" }, key: "workflow.final.notOpened" },
	draft: { view: { tone: "idle", glyph: "pr" }, key: "workflow.final.draft" },
	open: { view: { tone: "in-review", glyph: "pr" }, key: "workflow.final.open" },
	merged: { view: { tone: "merged", glyph: "merge" }, key: "workflow.final.merged" },
	closed: { view: { tone: "failure", glyph: "alert" }, key: "workflow.final.closed" },
};

export function FinalPrNode({ id, data }: NodeProps<FlowNode>) {
	const { t } = useTranslation();
	const { orientation } = useWorkflowMap();
	if (data.kind !== "final") return null;
	const { plan } = data;
	const state = plan.finalPr?.state ?? "";
	const { view, key } = finalViews[state];
	const closes = plan.nodes.filter((node) => node.kind !== "sync").length + 1;
	const title = t("workflow.final.title", { branch: plan.defaultBranch });
	return (
		<WorkflowNodeShell
			body={
				<>
					<CardTitle number={plan.finalPr?.number}>{title}</CardTitle>
					<BranchRow>
						<GitBranch aria-hidden="true" className="size-3.5 shrink-0" />
						<span className="truncate">{`${plan.issue.branch} → ${plan.defaultBranch}`}</span>
					</BranchRow>
					<RefChips>
						<RefChip>{t("workflow.final.closes", { count: closes })}</RefChip>
					</RefChips>
				</>
			}
			footer={
				<>
					<LetterAvatar letter={plan.autoMerge ? "D" : t("workflow.role.you").charAt(0).toUpperCase()} />
					<span>{t(plan.autoMerge ? "workflow.final.delegientIntegrates" : "workflow.final.youIntegrate")}</span>
				</>
			}
			handles={handlesFor("final", orientation)}
			id={id}
			kind="final"
			label={`${title}, ${t(key)}`}
			top={<WorkflowStatusPill label={t(key)} view={view} />}
		/>
	);
}
