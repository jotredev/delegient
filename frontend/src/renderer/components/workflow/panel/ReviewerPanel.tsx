import { agentLabel } from "@aoagents/product-ui";
import { useTranslation } from "react-i18next";
import { useWorkflowAgentDefaults } from "../../../hooks/useWorkflowAgentDefaults";
import type { WorkflowPlan } from "../../../hooks/useWorkflowPlanQuery";
import type { MessageKey } from "../../../i18n/messages";
import { formatClockTime } from "../../../lib/format-clock";
import { formatTimeCompact } from "../../../lib/format-time";
import { finalReviewOf, mapId, type WorkflowReviewer } from "../../../lib/workflow-graph";
import { lastRound, reviewerFailureView, roundVerdict, ruleChecksOf, type RoundVerdict, type RuleCheck } from "../../../lib/workflow-panel-model";
import { type ReviewerCardStatus, type StateView, reviewerCardStatus, reviewerCardView } from "../../../lib/workflow-presentation";
import { resolveAgentLine } from "../../../lib/workflow-agent";
import { ChatMarkdown } from "../../chat/ChatMarkdown";
import { Pressable } from "../../ui/pressable";
import { ReviewerDenials } from "../ReviewerDenials";
import { WorkflowStatusPill } from "../WorkflowStatusPill";
import type { WorkflowSelection } from "../WorkflowMapContext";
import { ChecklistRow, type ChecklistState } from "./ChecklistRow";
import { PanelEmpty } from "./PanelEmpty";
import { PanelFrame, type PanelLayout } from "./PanelFrame";
import { PanelSection } from "./PanelSection";
import { ReviewerFailureActions } from "./ReviewerFailureActions";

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

const nextKey: Record<ReviewerCardStatus, MessageKey> = {
	not_requested: "workflow.reviewer.finalNext.notRequested",
	scheduled: "workflow.reviewer.finalNext.notRequested",
	reviewing: "workflow.reviewer.next.reviewing",
	approved: "workflow.reviewer.finalNext.approved",
	changes_requested: "workflow.reviewer.finalNext.changes",
	cancelled: "workflow.reviewer.next.cancelled",
	retrying: "workflow.reviewer.next.retrying",
	failed: "workflow.reviewer.next.failed",
	no_review: "workflow.reviewer.notReviewed",
};

/** The failure, every round and the rules of one reviewer lane: the final PR's, or a part's past reviews. */
export function ReviewHistory({ reviewer, status, projectId, sessionId, noRoundsKey, settled, prUrl }: {
	reviewer: WorkflowReviewer;
	status: ReviewerCardStatus;
	projectId: string;
	/** The session the review belongs to, which a retry is asked for. */
	sessionId: string | null;
	noRoundsKey: MessageKey;
	/** Nothing more will be reviewed: verdicts and history stay, but nothing is offered or promised. */
	settled: boolean;
	/** The PR a retry is limited to. */
	prUrl?: string;
}) {
	const { t } = useTranslation();
	const latest = lastRound(reviewer);
	const rules = ruleChecksOf(reviewer);
	const failure = reviewerFailureView(reviewer);
	// Rounds are only the runs that reached a verdict, so none plus a failing streak means it never decided anything.
	const noVerdict = reviewer.rounds.length === 0 && failure !== null;
	const rounds = [...reviewer.rounds].sort((a, b) => a.round - b.round);
	return (
		<>
			{failure ? (
				<PanelSection title={t("workflow.reviewer.failure.title")}>
					<p data-testid="reviewer-failure">{t("workflow.reviewer.failure.summary", { count: failure.attempts, reason: t(failure.reasonKey) })}</p>
					{failure.denied ? <ReviewerDenials className="mt-1.5" denied={failure.denied} /> : null}
				</PanelSection>
			) : null}
			{status === "failed" && sessionId && !settled ? (
				<PanelSection title={t("workflow.reviewer.actions.title")}>
					<ReviewerFailureActions currentHarness={reviewer.agent || reviewer.plannedAgent || ""} projectId={projectId} prUrl={prUrl} workerSessionId={sessionId} />
				</PanelSection>
			) : null}
			<PanelSection title={t("workflow.reviewer.roundsTitle")}>
				{rounds.length === 0 ? (
					<PanelEmpty>
						{noVerdict && failure
							? t("workflow.reviewer.failedRounds", { count: failure.attempts, time: formatTimeCompact(failure.at) })
							: t(noRoundsKey)}
					</PanelEmpty>
				) : (
					<ol className="flex flex-col" data-testid="reviewer-rounds">
						{rounds.map((round) => (
							<Round key={round.runId || round.round} model={round.reviewerModel ?? ""} round={round} running={status === "reviewing" && round.round === latest?.round} />
						))}
					</ol>
				)}
			</PanelSection>
			{settled && latest === null ? null : (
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
			)}
		</>
	);
}

/**
 * The panel of the one reviewer card: what it reviews (the issue's final PR), what happens next, every round with
 * its verdict and text and the project rules it checked. Nothing the daemon does not report is written here.
 */
export function ReviewerPanel({ plan, layout, onClose, onSelect }: {
	plan: WorkflowPlan;
	layout: PanelLayout;
	onClose: () => void;
	onSelect: (selection: WorkflowSelection) => void;
}) {
	const { t } = useTranslation();
	const defaults = useWorkflowAgentDefaults(plan.projectId);
	const reviewer = finalReviewOf(plan);
	const status = reviewerCardStatus(reviewer, plan.finalPr?.state);
	const view = reviewerCardView(status);
	const prState = plan.finalPr?.state;
	const settled = prState === "merged" || prState === "closed";
	// What comes next depends on the final PR itself: once it is closed, no verdict leads anywhere.
	const next: MessageKey | null = settled && status !== "no_review"
		? prState === "merged" ? "workflow.reviewer.finalNext.merged" : "workflow.reviewer.finalNext.closed"
		: status === "failed" ? null : nextKey[status];
	const spec = resolveAgentLine({ agent: reviewer.agent || reviewer.plannedAgent || "", model: lastRound(reviewer)?.reviewerModel ?? "", effort: "" }, defaults.reviewer);
	return (
		<PanelFrame
			chips={<WorkflowStatusPill label={t(view.labelKey)} view={view} />}
			eyebrow={t("workflow.reviewer.finalTitle", { number: plan.issue.number })}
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
						{t("workflow.reviewer.reviews")}{" "}
						<Pressable
							className="rounded-sm font-medium text-foreground underline underline-offset-2 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring"
							data-open-final=""
							onClick={() => onSelect({ nodeId: mapId.final })}
						>
							{t("workflow.final.title", { branch: plan.defaultBranch })}
						</Pressable>
					</span>
				</>
			}
			onClose={onClose}
			title={plan.issue.title}
		>
			<div data-testid="reviewer-panel">
				<PanelSection title={t("workflow.reviewer.what")}>
					<p>{t("workflow.reviewer.finalWhatBody")}</p>
				</PanelSection>
				{next === null ? null : (
					<PanelSection title={t("workflow.reviewer.next")}>
						<p data-testid="reviewer-next">{t(next)}</p>
					</PanelSection>
				)}
				<ReviewHistory noRoundsKey="workflow.reviewer.finalNoRounds" projectId={plan.projectId} prUrl={plan.finalPr?.url} reviewer={reviewer} sessionId={plan.orchestratorSessionId || null} settled={settled} status={status} />
			</div>
		</PanelFrame>
	);
}
