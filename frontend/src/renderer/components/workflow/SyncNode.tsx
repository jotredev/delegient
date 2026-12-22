import type { NodeProps } from "@xyflow/react";
import { useTranslation } from "react-i18next";
import { GitBranch } from "@/components/app-icons";
import { type StateView, workerPillView } from "../../lib/workflow-presentation";
import { useWorkflowMap, type FlowNode } from "./WorkflowMapContext";
import { BranchRow, CardTitle, handlesFor, LetterAvatar, WorkflowNodeShell } from "./WorkflowNodeShell";
import { WorkflowStatusPill } from "./WorkflowStatusPill";

export function SyncNode({ id, data }: NodeProps<FlowNode>) {
	const { t } = useTranslation();
	const { orientation } = useWorkflowMap();
	if (data.kind !== "sync") return null;
	const { plan, node } = data;
	// A real sync node shows its own worker state; the ghost says idle, or syncing while the plan syncs.
	let label: string;
	let view: Pick<StateView, "tone" | "glyph" | "needsYou">;
	if (node) {
		const real = workerPillView(node);
		label = t(real.labelKey);
		view = real;
	} else if (plan.status === "syncing") {
		label = t("workflow.sync.syncing");
		view = { tone: "working", glyph: "spinner", needsYou: false };
	} else {
		label = t("workflow.sync.idle");
		view = { tone: "idle", glyph: "dot", needsYou: false };
	}
	const title = t("workflow.sync.title");
	return (
		<WorkflowNodeShell
			body={
				<>
					<CardTitle>{title}</CardTitle>
					<BranchRow>
						<GitBranch aria-hidden="true" className="size-3.5 shrink-0" />
						<span className="truncate">{t("workflow.sync.note")}</span>
					</BranchRow>
				</>
			}
			footer={
				<>
					<LetterAvatar letter="O" />
					<span>{t("workflow.role.orchestrator")}</span>
				</>
			}
			ghost={!node}
			handles={handlesFor("sync", orientation)}
			id={id}
			kind="sync"
			label={`${title}, ${label}`}
			needsYou={view.needsYou}
			top={<WorkflowStatusPill glyph={view.glyph} label={label} view={view} />}
		/>
	);
}
