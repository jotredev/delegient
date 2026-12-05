import { useQuery } from "@tanstack/react-query";
import { ChevronRight, FileDiff } from "lucide-react";
import { useTranslation } from "react-i18next";
import type { SessionPRSummary } from "../hooks/useSessionScmSummary";
import {
	sessionWorkspaceCommitSelectionQueryOptions,
	sessionWorkspaceHistoryQueryOptions,
	type FilesBranchTarget,
} from "../hooks/useSessionWorkspaceFiles";
import { ALL_COMMITS, buildReviewTarget, commitSelectionRequest } from "../lib/files-review-selection";
import { prBrowserUrl } from "../lib/pr-display";
import type { FileOpenOptions } from "./FileContentPane";
import { ProductExternalLink } from "./ProductExternalLink";
import { Button } from "./ui/button";

export function PRTabChanges({ hostId, onOpenChange, pr, sessionId }: {
	hostId?: string;
	onOpenChange?: (path: string, options: FileOpenOptions) => void;
	pr: SessionPRSummary;
	sessionId: string;
}) {
	const { t } = useTranslation();
	const errorMessage = t("files.error.loadWorkspace");
	const branch: FilesBranchTarget = {
		kind: "pull_request", number: pr.number, url: pr.url, branch: pr.sourceBranch, tipSha: pr.headSha,
	};
	const history = useQuery(sessionWorkspaceHistoryQueryOptions(sessionId, errorMessage, hostId, branch));
	// A daemon that sent the working branch's history cannot identify the PR range.
	const view = history.data?.view;
	const hasRange = view?.kind === "pull_request" && Boolean(view.tipSha && view.baseSha);
	const request = hasRange ? commitSelectionRequest(branch, ALL_COMMITS, undefined, history.data) : undefined;
	const selection = useQuery({
		...sessionWorkspaceCommitSelectionQueryOptions({
			commitShas: request?.commitShas ?? [],
			errorMessage,
			hostId,
			selectionKey: request?.selectionKey ?? "",
			sessionId,
			view: request?.view,
		}),
		enabled: Boolean(request),
	});
	const { source } = buildReviewTarget({ branch, changes: ALL_COMMITS, manifest: undefined, legacy: false, history: history.data });

	if (history.isPending || (request && selection.isPending)) {
		return <p className="m-0 text-sm text-muted-foreground" role="status">{t("files.loading")}</p>;
	}
	if (history.isError || !request || selection.isError || !selection.data?.combinable) {
		return (
			<div className="flex flex-wrap items-center gap-3 rounded-(--radius-group) bg-(--group) p-4">
				<p className="m-0 flex-1 text-sm text-muted-foreground">{errorMessage}</p>
				{history.isError || selection.isError ? (
					<Button onClick={() => void (history.isError ? history.refetch() : selection.refetch())} size="sm" variant="secondary">
						{t("files.retry")}
					</Button>
				) : null}
				<ProductExternalLink className="text-sm text-link hover:underline" href={prBrowserUrl(pr)}>
					{t(pr.provider === "gitlab" ? "inspector.review.openOnGitLab" : "pr.comments.openOnProvider")}
				</ProductExternalLink>
			</div>
		);
	}
	if (selection.data.files.length === 0) {
		return <p className="m-0 text-sm text-muted-foreground">{t("files.noChangesBase")}</p>;
	}
	return (
		<ul aria-label={t("inspector.git.changedFiles")} className="m-0 grid min-w-0 list-none gap-1 rounded-(--radius-group) bg-(--group) p-2">
			{selection.data.files.map((file) => {
				const row = (
					<>
						<FileDiff aria-hidden="true" className="size-icon-sm shrink-0 text-muted-foreground" />
						<span className="min-w-0 flex-1 break-all font-mono">{file.path}</span>
						<span className="shrink-0 font-mono text-caption tabular-nums">
							<span className="text-success">+{file.additions}</span>{" "}
							<span className="text-error">−{file.deletions}</span>
						</span>
					</>
				);
				const rowClass = "flex w-full min-w-0 items-center gap-2 rounded-(--radius-control) px-2.5 py-2 text-start text-sm";
				return (
					<li className="min-w-0" key={file.path}>
						{onOpenChange ? (
							<button
								className={`${rowClass} transition-colors hover:bg-flyout-accent focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring motion-reduce:transition-none`}
								onClick={() => onOpenChange(file.path, { mode: "diff", previousPath: file.previousPath, scope: "committed", source })}
								type="button"
							>
								{row}
								<ChevronRight aria-hidden="true" className="size-icon-2xs shrink-0 text-muted-foreground" />
							</button>
						) : <div className={rowClass}>{row}</div>}
					</li>
				);
			})}
		</ul>
	);
}
