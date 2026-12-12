import { useTranslation } from "react-i18next";
import { useWorkerChanges, useWorkerPrs } from "../../../hooks/useWorkflowPanelData";
import type { WorkflowPlan } from "../../../hooks/useWorkflowPlanQuery";
import { formatTimeCompact } from "../../../lib/format-time";
import { uncommittedSummary } from "../../../lib/workflow-panel-model";
import type { StateView } from "../../../lib/workflow-presentation";
import { ChecklistRow, type ChecklistState } from "./ChecklistRow";
import { ExternalButton, useOpenExternal } from "./ExternalButton";
import { conditionKey, useGateText } from "./gate-text";
import { PanelEmpty } from "./PanelEmpty";
import { PanelSection } from "./PanelSection";
import { WorkflowStatusPill } from "../WorkflowStatusPill";
import { Pressable } from "../../ui/pressable";
import type { MessageKey } from "../../../i18n/messages";

type PlanNode = WorkflowPlan["nodes"][number];

const prStateKey: Record<"draft" | "open" | "merged" | "closed", MessageKey> = {
	draft: "workflow.pr.state.draft",
	open: "workflow.pr.state.open",
	merged: "workflow.pr.state.merged",
	closed: "workflow.pr.state.closed",
};
const prStateView: Record<"draft" | "open" | "merged" | "closed", Pick<StateView, "tone" | "glyph">> = {
	draft: { tone: "idle", glyph: "pr" },
	open: { tone: "working", glyph: "pr" },
	merged: { tone: "merged", glyph: "merge" },
	closed: { tone: "failure", glyph: "pr" },
};

const mono = "rounded-md bg-(--sb-lane) px-1.5 py-0.5 font-mono text-xs [overflow-wrap:anywhere]";

function Stat({ value, label }: { value: number; label: string }) {
	return (
		<div className="flex flex-1 flex-col rounded-[10px] bg-(--sb-lane) px-2.5 py-2">
			<b className="text-xl font-medium tabular-nums">{value}</b>
			<span className="text-control text-muted-foreground">{label}</span>
		</div>
	);
}

/** Git: the branch and where it comes from, its push state, the pull request with its conditions, and the commits. */
export function WorkerGitTab({ plan, node }: { plan: WorkflowPlan; node: PlanNode }) {
	const { t } = useTranslation();
	const sessionId = node.workerSessionId;
	const git = node.git;
	const changes = useWorkerChanges(node.branch ? sessionId : null, true);
	const prs = useWorkerPrs(node.pr ? sessionId : null, true);
	const open = useOpenExternal();
	const gate = useGateText(node);
	const pr = prs.data?.find((candidate) => candidate.number === node.pr?.number) ?? prs.data?.[0];
	const wip = changes.data?.data ? uncommittedSummary(changes.data.data) : null;
	const base = git?.base || node.pr?.targetBranch || plan.issue.branch;
	const commits = pr?.commits ?? [];
	const commitUrl = (sha: string) => (pr?.url ? pr.url.replace(/\/pull\/\d+.*$/, `/commit/${sha}`) : null);

	if (!node.branch) {
		return (
			<PanelSection title={t("workflow.tab.git")}>
				<PanelEmpty>{t("workflow.git.noBranch")}</PanelEmpty>
			</PanelSection>
		);
	}
	const prState = node.pr?.state ?? null;
	return (
		<div data-testid="worker-git">
			<PanelSection title={t("workflow.git.branch")}>
				<div className="flex flex-wrap items-center gap-x-2 gap-y-1.5">
					<span className={mono}>{git?.branch || node.branch}</span>
					<span className="text-control text-muted-foreground">{t("workflow.git.from")}</span>
					<span className={mono}>{base}</span>
				</div>
				{git ? (
					<div className="mt-2.5 flex gap-2.5">
						<Stat label={t("workflow.git.commitsOnBranch")} value={git.commits} />
						<Stat label={t("workflow.git.behindBase", { branch: base })} value={git.behindBase} />
					</div>
				) : null}
				<ul className="mt-2.5 flex flex-col gap-1 text-control text-muted-foreground" data-testid="git-push-state">
					{git ? (
						<>
							<li>{git.remoteBranch === "" ? t("workflow.git.neverPushed") : git.lastPushedAt ? `${t("workflow.git.lastPush")}: ${formatTimeCompact(git.lastPushedAt)}` : t("workflow.git.pushUnknown")}</li>
							{git.unpushedCommits > 0 ? <li>{t("workflow.git.unpushed")}: <span className="tabular-nums text-foreground">{git.unpushedCommits}</span></li> : null}
						</>
					) : (
						<li>{t("workflow.git.pushUnknown")}</li>
					)}
					{wip ? <li>{t("workflow.git.uncommitted")}: <span className="tabular-nums text-foreground">{wip.files}</span></li> : null}
				</ul>
			</PanelSection>

			<PanelSection title={t("workflow.git.pr")}>
				{node.pr && prState ? (
					<>
						<div className="flex flex-wrap items-center gap-2">
							<span className="font-mono text-xs font-medium">#{node.pr.number}</span>
							<WorkflowStatusPill label={t(prStateKey[prState])} view={prStateView[prState]} />
							<span className="text-control text-muted-foreground">{t("workflow.git.prTo", { branch: node.pr.targetBranch || base })}</span>
							<ExternalButton className="ml-auto" url={node.pr.url}>{t("workflow.git.viewPr")}</ExternalButton>
						</div>
						<ul className="mt-2.5 flex flex-col gap-1.5">
							{gate.gate.conditions.map((condition) => (
								<ChecklistRow key={condition.id} state={(condition.ok === true ? "ok" : condition.ok === false ? "no" : "wait") satisfies ChecklistState}>
									{t(conditionKey[condition.id])}
								</ChecklistRow>
							))}
						</ul>
						<p className="mt-2">{gate.why}</p>
					</>
				) : (
					<PanelEmpty>{t("workflow.git.noPr")}</PanelEmpty>
				)}
			</PanelSection>

			<PanelSection title={`${t("workflow.git.commits")} · ${commits.length}`}>
				{commits.length === 0 ? (
					<PanelEmpty>{t("workflow.git.noCommits")}</PanelEmpty>
				) : (
					<ul className="flex flex-col">
						{commits.map((commit) => {
							const url = commitUrl(commit.sha);
							return (
								<li className="grid grid-cols-[auto_minmax(0,1fr)_auto] items-start gap-2 border-t border-(--sb-chip) py-2 text-control first:border-t-0 first:pt-0" key={commit.sha}>
									{url ? (
										<Pressable
											aria-label={`${t("workflow.changes.viewCommit")}: ${commit.sha.slice(0, 7)}`}
											className="rounded-sm font-mono text-xs text-(--sb-blue) focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring"
											onClick={() => open(url)}
										>
											{commit.sha.slice(0, 7)}
										</Pressable>
									) : (
										<span className="font-mono text-xs">{commit.sha.slice(0, 7)}</span>
									)}
									<span className="[overflow-wrap:anywhere]">{commit.headline}</span>
									<span className="whitespace-nowrap text-xs tabular-nums text-muted-foreground">{formatTimeCompact(commit.committedAt)}</span>
								</li>
							);
						})}
					</ul>
				)}
			</PanelSection>
		</div>
	);
}
