import { Fragment, useMemo, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import type { WorkspaceFileSummary } from "../../../hooks/useSessionWorkspaceFiles";
import { useParsedDiff } from "../../../hooks/useParsedDiff";
import { cn } from "../../../lib/utils";
import type { LineComment } from "../../../lib/workflow-panel-model";
import { FileStatusChip } from "./ChangedFileList";
import { PanelEmpty } from "./PanelEmpty";

const MAX_ROWS = 4000;

/** A reviewer's comment: who, which round when known, resolved or not, and the text. Flat, no outline. */
function CommentBox({ comment, reviewerAgent }: { comment: LineComment; reviewerAgent: string }) {
	const { t } = useTranslation();
	const who = comment.round === null
		? t("workflow.changes.reviewerComment", { agent: reviewerAgent })
		: t("workflow.changes.reviewerCommentRound", { agent: reviewerAgent, round: comment.round });
	return (
		<div className="rounded-[10px] bg-(--sb-card) px-3 py-2.5 font-sans text-[13px] leading-normal whitespace-normal" data-testid="reviewer-comment">
			<div className="mb-1.5 flex flex-wrap items-center gap-x-2 gap-y-1">
				<b className="font-medium">{who}</b>
				<span className={cn("rounded-[5px] px-1.5 py-px text-[11px] font-medium", comment.resolved ? "bg-(--sb-green-bg) text-(--sb-green)" : "bg-(--sb-coral-bg) text-(--sb-coral)")}>
					{t(comment.resolved ? "workflow.changes.commentResolved" : "workflow.changes.commentOpen")}
				</span>
			</div>
			<p className="[overflow-wrap:anywhere]">{comment.body}</p>
		</div>
	);
}

/**
 * ONE file's patch as a read-only table in the mockup's style, with the reviewer's comments under
 * their exact line. Comments whose line is not in the patch are listed on top, never dropped.
 */
export function FileDiffPane({ file, patch, deferred, deferredMessage, comments, reviewerAgent, headerAction, loading = false }: {
	file: WorkspaceFileSummary;
	patch: string;
	/** Why the daemon left the patch out (binary, too large…), when it did. */
	deferred: string | null;
	/** What to say instead of the editor hint when the patch is left out. */
	deferredMessage?: string;
	comments: readonly LineComment[];
	reviewerAgent: string;
	headerAction: ReactNode;
	loading?: boolean;
}) {
	const { t } = useTranslation();
	const { rows } = useParsedDiff(patch);
	const mine = useMemo(() => comments.filter((comment) => comment.path === file.path), [comments, file.path]);
	const shown = rows.slice(0, MAX_ROWS);
	const inPatch = new Set(shown.filter((row) => row.kind !== "del" && row.newNo !== null).map((row) => row.newNo as number));
	const orphans = mine.filter((comment) => !inPatch.has(comment.line));
	const byLine = new Map<number, LineComment[]>();
	for (const comment of mine) if (inPatch.has(comment.line)) byLine.set(comment.line, [...(byLine.get(comment.line) ?? []), comment]);
	return (
		<section className="mt-2.5 overflow-hidden rounded-[14px] bg-(--sb-card)" data-testid="file-diff">
			<div className="flex items-center gap-2 border-b border-(--sb-chip) px-3 py-2.5">
				<FileStatusChip status={file.status} />
				<span className="min-w-0 flex-1 truncate font-mono text-xs" style={{ direction: "rtl", textAlign: "left" }}>
					<bdi>{file.path}</bdi>
				</span>
				{headerAction}
			</div>
			{orphans.length > 0 ? (
				<div className="flex flex-col gap-2 border-b border-(--sb-chip) bg-(--sb-lane) p-2.5" data-testid="orphan-comments">
					<p className="text-xs text-muted-foreground">{t("workflow.changes.otherComments")}</p>
					{orphans.map((comment) => (
						<CommentBox comment={comment} key={comment.id} reviewerAgent={reviewerAgent} />
					))}
				</div>
			) : null}
			{deferred || rows.length === 0 || rows.length > MAX_ROWS ? (
				<div className="p-3">
					<PanelEmpty>{loading ? t("workflow.changes.loading") : deferred || rows.length > MAX_ROWS ? (deferredMessage ?? t("workflow.changes.deferred")) : t("workflow.changes.noDiff")}</PanelEmpty>
				</div>
			) : (
				<div className="scrollbar-none overflow-x-auto rounded-b-[14px]">
					<table className="w-full border-collapse font-mono text-xs leading-[1.6] [tab-size:4]">
						<tbody>
							{shown.map((row, index) => (
								<Fragment key={index}>
									<tr
										className={cn(
											row.kind === "add" && "bg-[color-mix(in_srgb,var(--sb-green)_13%,transparent)]",
											row.kind === "del" && "bg-[color-mix(in_srgb,var(--sb-coral)_13%,transparent)]",
											row.kind === "hunk" && "bg-(--sb-chip) text-muted-foreground",
										)}
										data-row={row.kind}
									>
										{row.kind === "hunk" ? (
											<td className="px-3 py-1" colSpan={3}>
												{row.text}
												{row.section ? ` ${row.section}` : ""}
											</td>
										) : (
											<>
												<td className="w-px select-none whitespace-nowrap px-1.5 text-right tabular-nums text-passive">{row.kind === "del" ? row.oldNo : row.newNo}</td>
												<td className={cn("w-px select-none px-1", row.kind === "add" && "text-(--sb-green)", row.kind === "del" && "text-(--sb-coral)")}>{row.kind === "add" ? "+" : row.kind === "del" ? "−" : ""}</td>
												<td className="whitespace-pre pl-0.5 pr-3">{row.text}</td>
											</>
										)}
									</tr>
									{row.kind !== "del" && row.newNo !== null && byLine.has(row.newNo) ? (
										<tr data-comment-line={row.newNo}>
											<td className="bg-(--sb-lane) px-2.5 py-2" colSpan={3}>
												<div className="flex flex-col gap-2">
													{(byLine.get(row.newNo) ?? []).map((comment) => (
														<CommentBox comment={comment} key={comment.id} reviewerAgent={reviewerAgent} />
													))}
												</div>
											</td>
										</tr>
									) : null}
								</Fragment>
							))}
						</tbody>
					</table>
				</div>
			)}
		</section>
	);
}
