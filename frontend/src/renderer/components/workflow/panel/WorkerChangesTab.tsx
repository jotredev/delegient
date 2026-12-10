import { agentLabel } from "@aoagents/product-ui";
import { useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { useWorkerChanges, useWorkerFileDiff, useWorkerPrs } from "../../../hooks/useWorkflowPanelData";
import type { WorkflowPlan } from "../../../hooks/useWorkflowPlanQuery";
import { parseUnifiedDiff } from "../../../lib/diff-parser";
import { formatTimeCompact } from "../../../lib/format-time";
import {
	filesFor,
	firstChangedLine,
	resolveSelectedPath,
	threadsToLineComments,
	type ChangesSelection,
} from "../../../lib/workflow-panel-model";
import { ChangedFileList } from "./ChangedFileList";
import { CommitPicker } from "./CommitPicker";
import { ExternalButton } from "./ExternalButton";
import { FileDiffPane } from "./FileDiffPane";
import { OpenInMenu } from "./OpenInMenu";
import { PanelEmpty } from "./PanelEmpty";
import { PanelSection } from "./PanelSection";

type PlanNode = WorkflowPlan["nodes"][number];

/**
 * Cambios: which changes (every commit, one commit, or the uncommitted work), the files of that
 * choice, and the diff of the ONE file picked, with the reviewer's comments on their lines.
 */
export function WorkerChangesTab({ plan, node }: { plan: WorkflowPlan; node: PlanNode }) {
	const { t } = useTranslation();
	const sessionId = node.workerSessionId;
	const changes = useWorkerChanges(sessionId, true);
	const prs = useWorkerPrs(node.pr ? sessionId : null, true);
	const [selection, setSelection] = useState<ChangesSelection>({ kind: "all" });
	const [pickedPath, setPickedPath] = useState<string | null>(null);

	const data = changes.data?.data ?? null;
	const pr = prs.data?.find((candidate) => candidate.number === node.pr?.number) ?? prs.data?.[0];
	const comments = useMemo(() => threadsToLineComments(pr?.threads, node.reviewer?.rounds ?? []), [pr?.threads, node.reviewer?.rounds]);
	const commentCounts = useMemo(() => {
		const counts: Record<string, number> = {};
		for (const comment of comments) counts[comment.path] = (counts[comment.path] ?? 0) + 1;
		return counts;
	}, [comments]);

	// A commit that is no longer listed falls back to every change.
	const effective: ChangesSelection = data && selection.kind === "commit" && !data.history.commits.some((commit) => commit.sha === selection.sha) ? { kind: "all" } : selection;
	const files = useMemo(() => (data ? filesFor(data, effective) : []), [data, effective]);
	const selectedPath = resolveSelectedPath(files, comments, pickedPath);
	const file = files.find((candidate) => candidate.path === selectedPath) ?? null;
	const diff = useWorkerFileDiff({ sessionId, selection: effective, path: selectedPath, enabled: file !== null });
	const patch = diff.data?.patch ?? "";
	const line = useMemo(() => firstChangedLine(parseUnifiedDiff(patch)), [patch]);

	if (!sessionId) return <PanelSection title={t("workflow.tab.changes")}><PanelEmpty>{t("workflow.changes.empty")}</PanelEmpty></PanelSection>;
	if (changes.isPending) return <PanelSection title={t("workflow.tab.changes")}><PanelEmpty>{t("workflow.changes.loading")}</PanelEmpty></PanelSection>;
	if (changes.isError) return <PanelSection title={t("workflow.tab.changes")}><PanelEmpty>{t("workflow.changes.error")}</PanelEmpty></PanelSection>;
	if (!data) return <PanelSection title={t("workflow.tab.changes")}><PanelEmpty>{t("workflow.changes.noWorkspace")}</PanelEmpty></PanelSection>;
	const nothing = data.manifest.files.length === 0 && data.history.commits.length === 0;
	if (nothing) return <PanelSection title={t("workflow.tab.changes")}><PanelEmpty>{t("workflow.changes.empty")}</PanelEmpty></PanelSection>;

	const commit = effective.kind === "commit" ? data.history.commits.find((candidate) => candidate.sha === effective.sha) : undefined;
	const commitUrl = commit && pr?.url ? pr.url.replace(/\/pull\/\d+.*$/, `/commit/${commit.sha}`) : null;
	const reviewerAgent = node.reviewer?.agent ? agentLabel(node.reviewer.agent) : t("workflow.role.reviewer");
	const editorSessionId = changes.data?.demo ? plan.orchestratorSessionId : sessionId;

	return (
		<div data-testid="worker-changes">
			<PanelSection>
				<CommitPicker data={data} onChange={(next) => { setSelection(next); setPickedPath(null); }} value={effective} />
				<div className="mx-0.5 mt-2 flex items-center gap-2.5 text-control text-muted-foreground">
					{effective.kind === "all" ? (
						<span>{t("workflow.changes.base", { branch: data.history.view?.baseRef ?? plan.issue.branch })}</span>
					) : effective.kind === "uncommitted" ? (
						<span>{t("workflow.changes.uncommittedMeta")}</span>
					) : (
						<span>{commit ? `${commit.author} · ${formatTimeCompact(commit.timestamp)}` : null}</span>
					)}
					{commitUrl ? <ExternalButton className="ml-auto" url={commitUrl}>{t("workflow.changes.viewCommit")}</ExternalButton> : null}
				</div>
				{files.length === 0 ? (
					<div className="mt-2.5"><PanelEmpty>{t("workflow.changes.empty")}</PanelEmpty></div>
				) : (
					<ChangedFileList commentCounts={commentCounts} files={files} onSelect={setPickedPath} selectedPath={selectedPath} />
				)}
			</PanelSection>
			{file ? (
				<FileDiffPane
					comments={comments}
					deferred={diff.data?.deferred ? "deferred" : diff.data?.error ?? null}
					file={file}
					headerAction={<OpenInMenu deleted={file.status === "deleted"} line={line} path={file.path} projectId={plan.projectId} sessionId={editorSessionId as string} />}
					loading={diff.isPending}
					patch={patch}
					reviewerAgent={reviewerAgent}
				/>
			) : null}
		</div>
	);
}
