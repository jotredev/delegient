import { useTranslation } from "react-i18next";
import type { WorkflowPlan } from "../../../hooks/useWorkflowPlanQuery";
import type { MessageKey } from "../../../i18n/messages";
import { formatClockTime } from "../../../lib/format-clock";
import { mapId } from "../../../lib/workflow-graph";
import { finalPrChecklist, subIssueNodes, summarizeChecks } from "../../../lib/workflow-panel-model";
import { workerStateView, type StateView } from "../../../lib/workflow-presentation";
import { cn } from "../../../lib/utils";
import { Pressable } from "../../ui/pressable";
import { WorkflowStatusPill } from "../WorkflowStatusPill";
import type { WorkflowSelection } from "../WorkflowMapContext";
import { ChecklistRow, type ChecklistState } from "./ChecklistRow";
import { ExternalButton, useOpenExternal } from "./ExternalButton";
import { PanelDisclosure } from "./PanelDisclosure";
import { PanelEmpty } from "./PanelEmpty";
import { PanelFrame, type PanelLayout } from "./PanelFrame";
import { PanelSection } from "./PanelSection";
import { CheckList } from "./WorkerSummaryTab";

type FinalState = "" | "draft" | "open" | "merged" | "closed";

const finalViews: Record<FinalState, { view: Pick<StateView, "tone" | "glyph">; key: MessageKey }> = {
	"": { view: { tone: "idle", glyph: "pr" }, key: "workflow.final.notOpened" },
	draft: { view: { tone: "idle", glyph: "pr" }, key: "workflow.final.draft" },
	open: { view: { tone: "in-review", glyph: "pr" }, key: "workflow.final.open" },
	merged: { view: { tone: "merged", glyph: "merge" }, key: "workflow.final.merged" },
	closed: { view: { tone: "failure", glyph: "alert" }, key: "workflow.final.closed" },
};

const state = (value: boolean | null): ChecklistState => (value === true ? "ok" : value === false ? "no" : "wait");

function Stat({ value, label, className }: { value: string; label: string; className?: string }) {
	return (
		<div className="flex flex-1 flex-col rounded-[10px] bg-(--sb-lane) px-2.5 py-2">
			<b className={cn("text-xl font-medium tabular-nums", className)}>{value}</b>
			<span className="text-control text-muted-foreground">{label}</span>
		</div>
	);
}

/** A sub-issue in «what is missing»: opens its worker. */
function SubIssueRow({ node, onOpen }: { node: WorkflowPlan["nodes"][number]; onOpen: () => void }) {
	const { t } = useTranslation();
	const done = node.state === "integrated";
	const view = workerStateView(node.state);
	return (
		<Pressable
			aria-label={`${t("workflow.summary.openWorker", { number: node.subIssue.number })}, ${node.subIssue.title}`}
			className="w-full rounded-md text-left focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring"
			data-sub-issue={node.id}
			onClick={onOpen}
		>
			<span className="[overflow-wrap:anywhere]">
				<span className="mr-1.5 font-mono text-xs text-muted-foreground">#{node.subIssue.number}</span>
				{node.subIssue.title}
			</span>
			<span className="block text-xs text-muted-foreground">
				{done ? t("workflow.finalPr.missing.integrated") : t(view.labelKey)}
				{node.pr ? ` · ${t("workflow.worker.pr", { number: node.pr.number })}` : ` · ${t("workflow.worker.noPr")}`}
			</span>
		</Pressable>
	);
}

/**
 * The panel of the final PR card: where it goes, whether it can be integrated into the default branch (five conditions, each with
 * its state in words), what is missing, the accumulated changes, what it refers to and what happens when it moves to ready.
 * A fact the daemon does not report stays a pending row, never a green one.
 */
export function FinalPrPanel({ plan, layout = "beside", onClose, onSelect }: {
	plan: WorkflowPlan;
	layout?: PanelLayout;
	onClose: () => void;
	onSelect: (selection: WorkflowSelection) => void;
}) {
	const { t } = useTranslation();
	const open = useOpenExternal();
	const pr = plan.finalPr;
	const branch = plan.defaultBranch;
	const list = finalPrChecklist(plan);
	const nodes = subIssueNodes(plan);
	const { view, key } = finalViews[pr?.state ?? ""];
	const checks = pr?.checks ?? [];
	const { passed, total } = summarizeChecks(checks);
	const merged = pr?.state === "merged";
	const remaining = list.subIssues.total - list.subIssues.done;
	const eyebrow = pr ? t("workflow.finalPr.eyebrow", { number: pr.number, issue: plan.issue.number }) : t("workflow.finalPr.eyebrowNone", { issue: plan.issue.number });
	const sentence = merged
		? t("workflow.finalPr.gate.merged", { branch })
		: !list.subIssues.ok
			? t("workflow.finalPr.gate.notYet", { count: remaining })
			: list.verdict === "yes"
				? t("workflow.finalPr.gate.ready")
				: t("workflow.finalPr.gate.blocked", { branch });
	const headline = merged || list.verdict === "yes" ? t("workflow.gate.yes") : t("workflow.gate.notYet");
	const good = merged || list.verdict === "yes";
	return (
		<PanelFrame
			chips={<WorkflowStatusPill label={t(key)} view={view} />}
			eyebrow={eyebrow}
			layout={layout}
			meta={
				<>
					<span className="flex flex-wrap items-center gap-x-1.5">
						<span className="font-mono text-xs">{plan.issue.branch}</span>
						<span>→</span>
						<span className="font-mono text-xs">{branch}</span>
					</span>
					{pr ? (
						<span className="flex flex-wrap items-center gap-x-1.5">
							{pr.openedAt ? <span>{t("workflow.finalPr.openedAt", { time: formatClockTime(pr.openedAt) })}</span> : null}
							<ExternalButton url={pr.url}>{t("workflow.panel.openOnGithub")}</ExternalButton>
						</span>
					) : null}
				</>
			}
			onClose={onClose}
			title={t("workflow.finalPr.heading", { branch })}
			width="default"
		>
			<div data-testid="final-pr-panel">
				{pr === null ? (
					<PanelSection>
						<PanelEmpty>{t("workflow.finalPr.notOpened")}</PanelEmpty>
					</PanelSection>
				) : null}
				<PanelSection data-testid="final-pr-gate" title={t("workflow.finalPr.gate.title", { branch })} tone={good ? "good" : undefined}>
					<p className={cn("mb-1 font-medium", good ? "text-(--sb-green)" : "text-(--sb-amber)")} data-gate-head="">{headline}</p>
					<p data-testid="final-pr-sentence">{sentence}</p>
					<ul className="mt-2 flex flex-col gap-1.5" data-testid="final-pr-conditions">
						<ChecklistRow state={list.subIssues.ok ? "ok" : "wait"}>{t("workflow.finalPr.cond.subIssues", { done: list.subIssues.done, total: list.subIssues.total })}</ChecklistRow>
						<ChecklistRow detail={total > 0 ? t("workflow.ci.greenCount", { passed, total }) : undefined} state={state(list.ci)}>
							{t("workflow.finalPr.cond.ci")}
						</ChecklistRow>
						<ChecklistRow state={state(list.conflicts)}>{t("workflow.finalPr.cond.conflicts", { branch })}</ChecklistRow>
						{list.upToDate === null ? (
							<ChecklistRow state="wait">{t("workflow.finalPr.cond.upToDateUnknown", { branch })}</ChecklistRow>
						) : (
							<ChecklistRow detail={list.upToDate.ok ? undefined : t("workflow.finalPr.cond.behind", { branch, count: list.upToDate.behind })} state={list.upToDate.ok ? "ok" : "wait"}>
								{t("workflow.finalPr.cond.upToDate", { branch })}
							</ChecklistRow>
						)}
						<ChecklistRow detail={list.yourReview === null ? t("workflow.finalPr.cond.yourReviewWhen") : undefined} state={state(list.yourReview)}>
							{t("workflow.finalPr.cond.yourReview")}
						</ChecklistRow>
					</ul>
					{checks.length > 0 ? (
						<PanelDisclosure summary={`${t("workflow.finalPr.ciWhatTitle")} (${t("workflow.ci.greenCount", { passed, total })})`}>
							<p className="mb-2 text-muted-foreground">{t("workflow.finalPr.ciWhatBody")}</p>
							<CheckList checks={checks} />
						</PanelDisclosure>
					) : null}
				</PanelSection>
				{!merged && nodes.length > 0 ? (
					<PanelSection data-testid="final-pr-missing" title={t("workflow.finalPr.missing.title", { branch })}>
						<p className="mb-2 text-control text-muted-foreground">{t("workflow.finalPr.missing.progress", { done: list.subIssues.done, total: list.subIssues.total })}</p>
						<div aria-hidden="true" className="mb-3 flex h-[5px] gap-0.5 overflow-hidden rounded-full">
							{nodes.map((node) => (
								<i className={cn("flex-1", node.state === "integrated" ? "bg-(--sb-purple)" : "bg-(--sb-chip)")} key={node.id} />
							))}
						</div>
						<ul className="flex flex-col gap-2.5">
							{nodes.map((node) => (
								<ChecklistRow key={node.id} state={node.state === "integrated" ? "ok" : "wait"}>
									<SubIssueRow node={node} onOpen={() => onSelect({ nodeId: mapId.worker(node.id) })} />
								</ChecklistRow>
							))}
							<ChecklistRow state="wait">
								{t("workflow.finalPr.missing.sync", { branch })}
								<span className="block text-xs text-muted-foreground">{t("workflow.finalPr.missing.syncBy")}</span>
							</ChecklistRow>
							<ChecklistRow state="wait">
								{t("workflow.finalPr.missing.you")}
								<span className="block text-xs text-muted-foreground">{t("workflow.finalPr.missing.youBy", { branch })}</span>
							</ChecklistRow>
						</ul>
					</PanelSection>
				) : null}
				<PanelSection data-testid="final-pr-changes" title={t("workflow.finalPr.accumulated")}>
					{pr?.changes ? (
						<>
							<div className="flex gap-2.5">
								<Stat label={t("workflow.finalPr.files", { count: pr.changes.files })} value={String(pr.changes.files)} />
								<Stat className="text-(--sb-green)" label={t("workflow.finalPr.linesAdded")} value={`+${pr.changes.additions}`} />
								<Stat className="text-(--sb-coral)" label={t("workflow.finalPr.linesRemoved")} value={`−${pr.changes.deletions}`} />
							</div>
							<p className="mt-2 text-control text-muted-foreground">{t("workflow.finalPr.accumulatedNote")}</p>
						</>
					) : (
						<PanelEmpty>{t("workflow.finalPr.accumulatedUnknown")}</PanelEmpty>
					)}
				</PanelSection>
				<PanelSection data-testid="final-pr-refs" title={t("workflow.finalPr.refs")}>
					<div className="flex flex-wrap gap-1.5">
						{[{ number: plan.issue.number, url: plan.issue.url }, ...nodes.map((node) => ({ number: node.subIssue.number, url: node.subIssue.url }))].map((ref) => (
							<Pressable
								aria-label={`${t("workflow.panel.openOnGithub")}: #${ref.number}`}
								className="rounded-full bg-(--sb-chip) px-2.5 py-0.5 font-mono text-xs focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring"
								data-ref={ref.number}
								key={ref.number}
								onClick={() => ref.url && open(ref.url)}
							>
								#{ref.number}
							</Pressable>
						))}
					</div>
				</PanelSection>
				<PanelSection data-testid="final-pr-steps" title={t("workflow.finalPr.steps.title")}>
					<ol className="flex flex-col gap-2">
						{(["1", "2", "3", "4"] as const).map((step) => (
							<li className="flex items-start gap-2.5" key={step}>
								<span aria-hidden="true" className="mt-px grid size-5 flex-none place-items-center rounded-full bg-(--sb-chip) text-[11px] font-medium tabular-nums">{step}</span>
								<span className="min-w-0 [overflow-wrap:anywhere]">{t(`workflow.finalPr.steps.${step}`, { branch })}</span>
							</li>
						))}
					</ol>
				</PanelSection>
			</div>
		</PanelFrame>
	);
}
