import { useState } from "react";
import { useTranslation } from "react-i18next";
import { useSessionWorkflowPlanQuery } from "../../hooks/useWorkflowPlanQuery";
import type { WorkspaceSession } from "../../types/workspace";
import { Button } from "../ui/button";
import { WorkflowMap, type WorkflowSelection } from "./WorkflowMap";

export const WORKFLOW_TAB_KEY = "workflow";

const messageClass = "flex size-full items-center justify-center gap-3 bg-background text-control text-passive";

/** The body of the Workflow tab: query states, then the map. */
export function WorkflowTab({ session, onGoToChat }: {
	session: WorkspaceSession;
	/** The tab stays mounted behind others; the parent hides it. */
	active: boolean;
	onGoToChat: () => void;
}) {
	const { t } = useTranslation();
	const { plan, isLoading, isError, refetch } = useSessionWorkflowPlanQuery(session.id);
	const [selection, setSelection] = useState<WorkflowSelection>(null);

	if (!plan) {
		if (isLoading) return <div className={messageClass}>{t("workflow.loading")}</div>;
		if (isError) {
			return (
				<div className={messageClass} role="alert">
					<span>{t("workflow.error")}</span>
					<Button onClick={refetch} size="sm" variant="secondary">
						{t("workflow.retry")}
					</Button>
				</div>
			);
		}
		return <div className={messageClass}>{t("workflow.empty")}</div>;
	}

	return (
		<div className="relative size-full bg-background p-2" data-testid="workflow-tab">
			{plan.nodes.length === 0 ? (
				<p className="pointer-events-none absolute inset-x-0 top-5 z-10 text-center text-control text-passive">
					{t("workflow.empty")}
				</p>
			) : null}
			<WorkflowMap onGoToChat={onGoToChat} onSelect={setSelection} plan={plan} selection={selection} />
		</div>
	);
}
