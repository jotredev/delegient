import { agentLabel } from "@aoagents/product-ui";
import { useTranslation } from "react-i18next";
import { useWorkflowAgentDefaults } from "../../../hooks/useWorkflowAgentDefaults";
import type { WorkflowPlan } from "../../../hooks/useWorkflowPlanQuery";
import type { MessageKey } from "../../../i18n/messages";
import { formatClockTime } from "../../../lib/format-clock";
import { formatTimeCompact } from "../../../lib/format-time";
import { mapId } from "../../../lib/workflow-graph";
import { lastRound, reviewerFailureView, reviewerNextKey, roundVerdict, ruleChecksOf, type RoundVerdict, type RuleCheck } from "../../../lib/workflow-panel-model";
import { type StateView, reviewerCardView, toneClass, workerPillView } from "../../../lib/workflow-presentation";
import { resolveAgentLine } from "../../../lib/workflow-agent";
import { cn } from "../../../lib/utils";
import { ChatMarkdown } from "../../chat/ChatMarkdown";
import { Pressable } from "../../ui/pressable";
import { ReviewerDenials } from "../ReviewerDenials";
import { WorkflowStatusPill } from "../WorkflowStatusPill";
import type { WorkflowSelection } from "../WorkflowMapContext";
import { ChecklistRow, type ChecklistState } from "./ChecklistRow";
import { ExternalButton } from "./ExternalButton";
import { PanelEmpty } from "./PanelEmpty";
import { PanelFrame, type PanelLayout } from "./PanelFrame";
import { PanelSection } from "./PanelSection";
import { ReviewerFailureActions } from "./ReviewerFailureActions";

type PlanNode = WorkflowPlan["nodes"][number];

const role = "font-medium text-foreground";

const verdictView: Record<RoundVerdict, { view: Pick<StateView, "tone" | "glyph">; key: MessageKey }> = {
	approved: { view: { tone: "ready", glyph: "check" }, key: "workflow.reviewer.approved" },
	changes_requested: { view: { tone: "failure", glyph: "alert" }, key: "workflow.reviewer.changesRequested" },
	running: { view: { tone: "validating", glyph: "spinner" }, key: "workflow.reviewer.reviewing" },
	none: { view: { tone: "idle", glyph: "dot" }, key: "workflow.reviewer.verdict.none" },
};

const ruleState: Record<RuleCheck["status"], ChecklistState> = { passed: "ok", failed: "no", pending: "wait" };
const ruleKey: Record<RuleCheck["status"], MessageKey> = {
	passed: "workflow.reviewer.rule.passed",
	failed: "workflow.reviewer.rule.failed",
	pending: "workflow.reviewer.rule.pending",
};

/** One review round: which commit, when, what it decided and what it wrote. */
function Round({ round, running, model }: { round: NonNullable<ReturnType<typeof lastRound>>; running: boolean; model: string }) {
	const { t } = useTranslation();
	const verdict = verdictView[roundVerdict(round, running)];
	return (
		<li className="flex flex-col gap-1.5 border-t border-(--sb-chip) py-3 first:border-t-0 first:pt-0 last:pb-0" data-round={round.round} data-verdict={roundVerdict(round, running)}>
			<div className="flex flex-wrap items-center gap-x-2 gap-y-1">
				<span className="font-medium">{t("workflow.reviewer.roundCommit", { round: round.round, commit: round.commit.slice(0, 7) })}</span>
				<span className="text-xs tabular-nums text-muted-foreground">{formatClockTime(round.createdAt)}</span>
				<span className="ml-auto">
					<WorkflowStatusPill label={t(verdict.key)} view={verdict.view} />
				</span>
			</div>
			{model ? <span className="font-mono text-xs text-muted-foreground">{model}</span> : null}
			{round.body ? <ChatMarkdown className="text-sm" safeOrigin text={round.body} /> : null}
		</li>
	);
}

function RuleRow({ check }: { check: RuleCheck }) {
	const { t } = useTranslation();
	return (
		<ChecklistRow state={ruleState[check.status]}>
			<span className="[overflow-wrap:anywhere]" data-rule-status={check.status}>{check.text}</span>
			<span className="block text-xs text-muted-foreground">
				<span className="sr-only">{t(ruleKey[check.status])}. </span>
				{check.source ? <span className="font-mono">{check.sourceLine > 0 ? t("workflow.reviewer.rule.source", { source: check.source, line: check.sourceLine }) : check.source}</span> : null}
			</span>
		</ChecklistRow>
	);
}

/**
 * The panel of a reviewer card: who it reviews, what it checks, every round with its verdict and text, what
 * happens next and the project rules it checked one by one. Nothing the daemon does not report is written here.
 */
export function ReviewerPanel({ plan, node, layout, onClose, onSelect }: {
	plan: WorkflowPlan;
	node: PlanNode;
	layout: PanelLayout;
	onClose: () => void;
	onSelect: (selection: WorkflowSelection) => void;
}) {
	const { t } = useTranslation();
	const defaults = useWorkflowAgentDefaults(plan.projectId);
	const reviewer = node.reviewer;
	const eyebrow = t("workflow.reviewer.title", { number: node.subIssue.number });
	if (!reviewer) {
		return (
			<PanelFrame eyebrow={eyebrow} layout={layout} onClose={onClose} title={t("workflow.reviewer.title", { number: node.subIssue.number })}>
				<PanelSection><PanelEmpty>{t("workflow.reviewer.none")}</PanelEmpty></PanelSection>
			</PanelFrame>
		);
	}
	const view = reviewerCardView(reviewer, node);
	const latest = lastRound(reviewer);
	const spec = resolveAgentLine({ agent: reviewer.agent || reviewer.plannedAgent || "", model: latest?.reviewerModel ?? "", effort: "" }, defaults.reviewer);
	const worker = resolveAgentLine({ agent: node.agent, model: "", effort: "" }, defaults.worker);
	const workerView = workerPillView(node);
	const rules = ruleChecksOf(reviewer);
	const failure = reviewerFailureView(reviewer);
	// Rounds are only the runs that reached a verdict, so none plus a failing streak means it never decided anything.
	const noVerdict = reviewer.rounds.length === 0 && failure !== null;
	const criteria = node.brief?.criteria ?? [];
	const rounds = [...reviewer.rounds].sort((a, b) => a.round - b.round);
	return (
		<PanelFrame
			chips={<WorkflowStatusPill label={t(view.labelKey)} view={view} />}
			eyebrow={eyebrow}
			layout={layout}
			meta={
				<>
					<span>
						<span className={role}>{t("workflow.role.reviewer")}</span>
						{spec.agent ? ` · ${agentLabel(spec.agent)}` : null}
						{spec.model ? (
							<>
								{" · "}
								<span className="font-mono text-xs">{spec.model}</span>
							</>
						) : null}
					</span>
					<span>
						{t("workflow.reviewer.reviews")} <span className={role}>{t("workflow.role.worker")}</span>
						{worker.agent ? ` · ${agentLabel(worker.agent)}` : null}{" "}
						<Pressable
							aria-label={`${t("workflow.summary.openWorker", { number: node.subIssue.number })}, ${t(workerView.labelKey)}`}
							className={cn("inline-flex items-center rounded-full bg-[color-mix(in_srgb,var(--wf-tone)_13%,transparent)] px-2 py-0.5 text-[11.5px] font-medium text-(--wf-tone) focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring", toneClass(workerView.tone))}
							data-open-worker=""
							onClick={() => onSelect({ nodeId: mapId.worker(node.id) })}
						>
							#{node.subIssue.number}
						</Pressable>
					</span>
				</>
			}
			onClose={onClose}
			title={node.subIssue.title}
		>
			<div data-testid="reviewer-panel">
				{failure ? (
					<PanelSection title={t("workflow.reviewer.failure.title")}>
						<p data-testid="reviewer-failure">{t("workflow.reviewer.failure.summary", { count: failure.attempts, reason: t(failure.reasonKey) })}</p>
						{failure.denied ? <ReviewerDenials className="mt-1.5" denied={failure.denied} /> : null}
					</PanelSection>
				) : null}
				{reviewer.status === "failed" && node.workerSessionId ? (
					<PanelSection title={t("workflow.reviewer.actions.title")}>
						<ReviewerFailureActions currentHarness={reviewer.agent || reviewer.plannedAgent || ""} projectId={plan.projectId} workerSessionId={node.workerSessionId} />
					</PanelSection>
				) : null}
				<PanelSection title={t("workflow.reviewer.what")}>
					<p>{t("workflow.reviewer.whatBody")}</p>
					{criteria.length > 0 ? (
						<ul className="mt-2.5 flex flex-col gap-1.5" data-testid="reviewer-criteria">
							{criteria.map((criterion) => (
								<ChecklistRow key={criterion.text} state={criterion.status === "met" ? "ok" : criterion.status === "unmet" ? "no" : "wait"}>
									{criterion.text}
								</ChecklistRow>
							))}
						</ul>
					) : null}
					{node.subIssue.url ? (
						<div className="mt-1.5">
							<ExternalButton url={node.subIssue.url}>{t("workflow.summary.openSubIssue")}</ExternalButton>
						</div>
					) : null}
				</PanelSection>
				<PanelSection title={t("workflow.reviewer.roundsTitle")}>
					{rounds.length === 0 ? (
						<PanelEmpty>
							{noVerdict && failure
								? t("workflow.reviewer.failedRounds", { count: failure.attempts, time: formatTimeCompact(failure.at) })
								: t("workflow.reviewer.noRounds")}
						</PanelEmpty>
					) : (
						<ol className="flex flex-col" data-testid="reviewer-rounds">
							{rounds.map((round) => (
								<Round key={round.runId || round.round} model={round.reviewerModel ?? ""} round={round} running={reviewer.status === "reviewing" && round.round === latest?.round} />
							))}
						</ol>
					)}
				</PanelSection>
				{failure && reviewer.status === "failed" ? null : (
					<PanelSection title={t("workflow.reviewer.next")}>
						<p data-testid="reviewer-next">{t(reviewerNextKey(reviewer.status, node.state === "integrated"))}</p>
					</PanelSection>
				)}
				<PanelSection title={t("workflow.reviewer.rules")}>
					<p className="mb-2.5 text-control text-muted-foreground" data-testid="rules-intro">
						{t(noVerdict ? "workflow.reviewer.rulesNoVerdict" : rules.intro === "unavailable" ? "workflow.reviewer.rulesUnavailable" : rules.intro === "pending" ? "workflow.reviewer.rulesPending" : "workflow.reviewer.rulesDone")}
					</p>
					{rules.checks.length > 0 ? (
						<ul className="flex flex-col gap-2.5" data-testid="reviewer-rules">
							{rules.checks.map((check) => (
								<RuleRow check={check} key={check.id || check.text} />
							))}
						</ul>
					) : null}
				</PanelSection>
			</div>
		</PanelFrame>
	);
}
