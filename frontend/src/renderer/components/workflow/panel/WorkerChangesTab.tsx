import { agentLabel } from "@aoagents/product-ui";
import { useContext, useMemo, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { useWorkerChanges, useWorkerPrFiles, useWorkerPrs } from "../../../hooks/useWorkflowPanelData";
import type { WorkflowPlan } from "../../../hooks/useWorkflowPlanQuery";
import { useWorkspaceQuery } from "../../../hooks/useWorkspaceQuery";
import { filesProjectKind } from "../../../lib/files-review-selection";
import { chooseChangesSource, threadsToLineComments, type LineComment } from "../../../lib/workflow-panel-model";
import { buildStaticReview } from "../../diffs/static-review";
import type { FileOpenOptions } from "../../FileContentPane";
import { SessionFileExplorer } from "../../SessionFileExplorer";
import { WorkflowActiveContext } from "../WorkflowActiveContext";
import { ExternalButton } from "./ExternalButton";
import { OpenInMenu, OpenInUnavailable } from "./OpenInMenu";
import { PanelEmpty } from "./PanelEmpty";
import { PanelSection } from "./PanelSection";

type PlanNode = WorkflowPlan["nodes"][number];
type OpenFile = (path: string, options?: FileOpenOptions) => void;

/** The session's Files view as a card filling what is left of the panel. */
function ExplorerCard({ children }: { children: ReactNode }) {
	return <div className="mt-2.5 min-h-0 flex-1 overflow-hidden rounded-[14px] bg-background">{children}</div>;
}

/**
 * The changes of a worker whose worktree no longer exists, read from its pull request on GitHub: the
 * same review as the session, without whatever needs local files or a worker to receive a comment.
 * A note says where the changes come from.
 */
function PrChangesView({ sessionId, pr, demo = false, comments, reviewerAgent }: {
	sessionId: string;
	pr: { number: number; url: string };
	/** The dev demo has no daemon to read a worktree from, so it reviews the demo PR's patches. */
	demo?: boolean;
	comments: readonly LineComment[];
	reviewerAgent: string;
}) {
	const { t } = useTranslation();
	const active = useContext(WorkflowActiveContext);
	const query = useWorkerPrFiles(sessionId, pr, true);
	const remote = query.data?.files;
	const review = useMemo(() => buildStaticReview(remote ?? [], `pr-${pr.number}`), [remote, pr.number]);
	const title = t("workflow.tab.changes");

	if (query.isPending) return <PanelSection title={title}><PanelEmpty>{t("workflow.changes.loading")}</PanelEmpty></PanelSection>;
	if (query.isError) return <PanelSection title={title}><PanelEmpty>{t("workflow.changes.prError")}</PanelEmpty></PanelSection>;
	return (
		<div className="flex min-h-0 flex-1 flex-col" data-testid="worker-changes-pr">
			{demo ? null : (
				<PanelSection className="shrink-0">
					<div className="mx-0.5 flex items-center gap-2.5 text-control text-muted-foreground">
						<span className="min-w-0 flex-1">{t("workflow.changes.fromPr", { number: pr.number })}</span>
						<ExternalButton className="shrink-0" url={pr.url}>{t("workflow.git.viewPr")}</ExternalButton>
						<OpenInUnavailable reason={t("workflow.open.noLocalFile")} />
					</div>
					{query.data.truncated ? <p className="mx-0.5 mt-2 text-control text-muted-foreground">{t("workflow.changes.prTruncated")}</p> : null}
				</PanelSection>
			)}
			{review.target.files?.length ? (
				<ExplorerCard>
					<SessionFileExplorer
						active={active}
						commentsUnavailableReason={t("workflow.changes.noComments")}
						localFilesUnavailableReason={t("workflow.changes.noLocalFiles")}
						reviewerAgent={reviewerAgent}
						reviewerComments={comments}
						sessionId={sessionId}
						staticReview={review}
					/>
				</ExplorerCard>
			) : (
				<PanelSection><PanelEmpty>{t("workflow.changes.empty")}</PanelEmpty></PanelSection>
			)}
		</div>
	);
}

/** The worker's worktree through the session's own Files view, under its base branch and «Abrir en». */
function WorktreeChangesView({ plan, node, sessionId, baseBranch, comments, reviewerAgent, onOpenFile }: {
	plan: WorkflowPlan;
	node: PlanNode;
	sessionId: string;
	baseBranch: string;
	comments: readonly LineComment[];
	reviewerAgent: string;
	onOpenFile?: OpenFile;
}) {
	const { t } = useTranslation();
	const active = useContext(WorkflowActiveContext);
	const workspaces = useWorkspaceQuery({ includeCloud: false }).data;
	const projectKind = filesProjectKind({ workspaceId: plan.projectId, kind: "worker" }, workspaces?.find((workspace) => workspace.id === plan.projectId)?.kind);
	return (
		<div className="flex min-h-0 flex-1 flex-col" data-testid="worker-changes">
			<div className="mx-0.5 mt-2.5 flex shrink-0 items-center gap-2.5 text-control text-muted-foreground">
				<span className="min-w-0 flex-1 truncate">{t("workflow.changes.base", { branch: baseBranch })}</span>
				<OpenInMenu projectId={plan.projectId} sessionId={sessionId} />
			</div>
			<ExplorerCard>
				<SessionFileExplorer
					active={active}
					checkedOutBranch={node.branch || undefined}
					onOpenFile={onOpenFile ? (path, options) => onOpenFile(path, { ...options, sessionId }) : undefined}
					projectKind={projectKind}
					reviewerAgent={reviewerAgent}
					reviewerComments={comments}
					sessionId={sessionId}
				/>
			</ExplorerCard>
		</div>
	);
}

/**
 * Cambios: the worker's changes as the session's Files view shows them, with the reviewer's comments
 * on their lines. From the worktree while it exists, from the pull request once it is gone.
 */
export function WorkerChangesTab({ plan, node, onOpenFile }: { plan: WorkflowPlan; node: PlanNode; onOpenFile?: OpenFile }) {
	const { t } = useTranslation();
	const sessionId = node.workerSessionId;
	const changes = useWorkerChanges(sessionId, true);
	const prs = useWorkerPrs(node.pr ? sessionId : null, true);

	const data = changes.data?.data ?? null;
	const pr = prs.data?.find((candidate) => candidate.number === node.pr?.number) ?? prs.data?.[0];
	const comments = useMemo(() => threadsToLineComments(pr?.threads, node.reviewer?.rounds ?? []), [pr?.threads, node.reviewer?.rounds]);
	const title = t("workflow.tab.changes");

	if (!sessionId) return <PanelSection title={title}><PanelEmpty>{t("workflow.changes.empty")}</PanelEmpty></PanelSection>;
	if (changes.isPending) return <PanelSection title={title}><PanelEmpty>{t("workflow.changes.loading")}</PanelEmpty></PanelSection>;
	if (changes.isError) return <PanelSection title={title}><PanelEmpty>{t("workflow.changes.error")}</PanelEmpty></PanelSection>;
	const source = chooseChangesSource(data, node.pr ? { number: node.pr.number, url: node.pr.url } : null);
	const reviewerAgent = node.reviewer?.agent ? agentLabel(node.reviewer.agent) : t("workflow.role.reviewer");
	if (source.kind === "pr") return <PrChangesView comments={comments} pr={source} reviewerAgent={reviewerAgent} sessionId={sessionId} />;
	if (!data) return <PanelSection title={title}><PanelEmpty>{t("workflow.changes.noWorkspace")}</PanelEmpty></PanelSection>;
	const nothing = data.manifest.files.length === 0 && data.history.commits.length === 0;
	if (nothing) return <PanelSection title={title}><PanelEmpty>{t("workflow.changes.empty")}</PanelEmpty></PanelSection>;
	if (changes.data?.demo) return <PrChangesView comments={comments} demo pr={{ number: node.pr?.number ?? 0, url: node.pr?.url ?? "" }} reviewerAgent={reviewerAgent} sessionId={sessionId} />;

	return (
		<WorktreeChangesView
			baseBranch={data.history.view?.baseRef ?? plan.issue.branch}
			comments={comments}
			node={node}
			onOpenFile={onOpenFile}
			plan={plan}
			reviewerAgent={reviewerAgent}
			sessionId={sessionId}
		/>
	);
}
