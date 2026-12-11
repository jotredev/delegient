import { agentLabel } from "@aoagents/product-ui";
import { useEffect, useState } from "react";
import { Trans, useTranslation } from "react-i18next";
import { useWorkflowAgentDefaults } from "../../../hooks/useWorkflowAgentDefaults";
import { useSessionView } from "../../../hooks/useWorkflowPanelData";
import type { WorkflowPlan } from "../../../hooks/useWorkflowPlanQuery";
import { resolveAgentLine } from "../../../lib/workflow-agent";
import { issueTally } from "../../../lib/workflow-panel-model";
import { planStatusView } from "../../../lib/workflow-presentation";
import { formatEffortLabel } from "../../settings/EffortPicker";
import { WorkflowStatusPill } from "../WorkflowStatusPill";
import type { WorkflowSelection } from "../WorkflowMapContext";
import { IssueInstructionsTab } from "./IssueInstructionsTab";
import { IssueSummaryTab } from "./IssueSummaryTab";
import { IssueTabs } from "./IssueTabs";
import { ISSUE_TABS, WIDE_ISSUE_TABS, type IssueTab } from "./issue-tabs";
import { LiveDuration } from "./LiveDuration";
import { PanelEmpty } from "./PanelEmpty";
import { PanelFrame, type PanelLayout, type PanelWidth } from "./PanelFrame";
import { PanelSection } from "./PanelSection";

export { ISSUE_TABS, type IssueTab };

const role = "font-medium text-foreground";
/** The clock runs only while the plan is being worked on; once it waits for the person or is over it stands still. */
const RUNNING: ReadonlySet<WorkflowPlan["status"]> = new Set(["running", "syncing"]);

/** What an issue tab shows. Workers and Tiempo arrive with the next change. */
function IssueTabBody({ tab, plan, focusRequest, focusKey, onFocused, onSelect }: { tab: IssueTab; plan: WorkflowPlan; focusRequest: boolean; focusKey: unknown; onFocused: () => void; onSelect: (selection: WorkflowSelection) => void }) {
	const { t } = useTranslation();
	if (tab === "summary") return <IssueSummaryTab onSelect={onSelect} plan={plan} />;
	if (tab === "instructions") return <IssueInstructionsTab focusKey={focusKey} focusRequest={focusRequest} onFocused={onFocused} plan={plan} />;
	return (
		<PanelSection>
			<PanelEmpty>{t("workflow.detail.pending")}</PanelEmpty>
		</PanelSection>
	);
}

/**
 * The panel of the issue card: header (number, title, state, the orchestrator and the live «lleva» clock) and
 * four tabs. `section: "request"` (from «Ver lo que le pediste») opens Instrucciones with «Lo que pediste» focused.
 * `nonce` changes on every selection, so asking again while the panel is already open focuses it again.
 */
export function IssuePanel({ plan, section, nonce, layout = "beside", onClose, onSelect, onWidth }: {
	plan: WorkflowPlan;
	section?: "request";
	nonce?: unknown;
	layout?: PanelLayout;
	onClose: () => void;
	onSelect: (selection: WorkflowSelection) => void;
	onWidth: (width: PanelWidth) => void;
}) {
	const { t } = useTranslation();
	const [tab, setTab] = useState<IssueTab>(section === "request" ? "instructions" : "summary");
	const [focusRequest, setFocusRequest] = useState(section === "request");
	useEffect(() => {
		if (section !== "request") return;
		setTab("instructions");
		setFocusRequest(true);
	}, [section, nonce]);
	useEffect(() => onWidth(WIDE_ISSUE_TABS.has(tab) ? "wide" : "default"), [tab, onWidth]);

	const defaults = useWorkflowAgentDefaults(plan.projectId);
	const session = useSessionView(plan.orchestratorSessionId);
	const view = planStatusView(plan.status);
	const orchestrator = resolveAgentLine({ agent: session.data?.harness ?? "", model: session.data?.model ?? "", effort: session.data?.effort ?? "" }, defaults.orchestrator);
	const effort = orchestrator.effort ? t("workflow.footer.reasoning", { level: formatEffortLabel(orchestrator.effort, t).toLowerCase() }) : "";
	const tally = issueTally(plan);
	return (
		<PanelFrame
			chips={<WorkflowStatusPill label={t(view.labelKey)} view={view} />}
			eyebrow={`#${plan.issue.number} · ${t("workflow.role.orchestrator")}`}
			layout={layout}
			meta={
				<>
					<span>
						<span className={role}>{t("workflow.role.orchestrator")}</span>
						{orchestrator.agent ? ` · ${agentLabel(orchestrator.agent)}` : null}
						{orchestrator.model ? (
							<>
								{" · "}
								<span className="font-mono text-xs">{orchestrator.model}</span>
							</>
						) : null}
						{effort ? ` · ${effort}` : null}
					</span>
					<span data-testid="issue-tally">
						{t("workflow.issue.subIssues", { count: tally.total })}
						{tally.total > 0 ? ` · ${t("workflow.issue.tally", { integrated: tally.integrated, working: tally.working, waiting: tally.waiting })}` : null}
						{plan.startedAt ? (
							<>
								{" · "}
								<Trans
									components={{ clock: <LiveDuration baseSeconds={plan.totals.issueElapsedSeconds} deltaPerSecond={RUNNING.has(plan.status) ? 1 : 0} since={Date.parse(plan.serverNow)} /> }}
									i18nKey="workflow.issue.elapsed"
									t={t}
								/>
							</>
						) : null}
					</span>
				</>
			}
			onClose={onClose}
			tabs={<IssueTabs onValueChange={setTab} value={tab} />}
			title={plan.issue.title}
			width={WIDE_ISSUE_TABS.has(tab) ? "wide" : "default"}
		>
			<IssueTabBody focusKey={nonce} focusRequest={focusRequest} onFocused={() => setFocusRequest(false)} onSelect={onSelect} plan={plan} tab={tab} />
		</PanelFrame>
	);
}
