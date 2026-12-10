import { useRef, type KeyboardEvent } from "react";
import { useTranslation } from "react-i18next";
import type { WorkspaceFileSummary } from "../../../hooks/useSessionWorkspaceFiles";
import type { MessageKey } from "../../../i18n/messages";
import { cn } from "../../../lib/utils";
import { Pressable } from "../../ui/pressable";
import { Tooltip, TooltipContent, TooltipTrigger } from "../../ui/tooltip";

const statusKey: Record<WorkspaceFileSummary["status"], MessageKey> = {
	added: "workflow.changes.status.added",
	modified: "workflow.changes.status.modified",
	deleted: "workflow.changes.status.deleted",
	renamed: "workflow.changes.status.renamed",
	unmodified: "workflow.changes.status.modified",
};

const statusTone: Record<WorkspaceFileSummary["status"], string> = {
	added: "bg-(--sb-green-bg) text-(--sb-green)",
	modified: "bg-(--sb-blue-bg) text-(--sb-blue)",
	renamed: "bg-(--sb-blue-bg) text-(--sb-blue)",
	unmodified: "bg-(--sb-blue-bg) text-(--sb-blue)",
	deleted: "bg-(--sb-coral-bg) text-(--sb-coral)",
};

/** The status in words (never colour alone), tinted by the board's tokens. */
export function FileStatusChip({ status }: { status: WorkspaceFileSummary["status"] }) {
	const { t } = useTranslation();
	return <span className={cn("shrink-0 whitespace-nowrap rounded-[5px] px-1.5 py-px text-[11px] font-medium", statusTone[status])}>{t(statusKey[status])}</span>;
}

/** Added and deleted lines with tabular figures. */
export function LineCounts({ additions, deletions }: { additions: number; deletions: number }) {
	return (
		<span className="whitespace-nowrap font-mono text-xs tabular-nums">
			<span className="text-(--sb-green)">+{additions}</span> <span className="text-(--sb-coral)">−{deletions}</span>
		</span>
	);
}

/** The files of the chosen changes as a listbox: ArrowUp/Down/Home/End move, Enter or click selects. */
export function ChangedFileList({ files, selectedPath, onSelect, commentCounts }: {
	files: readonly WorkspaceFileSummary[];
	selectedPath: string | null;
	onSelect: (path: string) => void;
	commentCounts: Readonly<Record<string, number>>;
}) {
	const { t } = useTranslation();
	const listRef = useRef<HTMLDivElement>(null);
	const move = (event: KeyboardEvent<HTMLDivElement>) => {
		const options = Array.from(listRef.current?.querySelectorAll<HTMLElement>("[role='option']") ?? []);
		const index = options.findIndex((option) => option === document.activeElement);
		const next = event.key === "ArrowDown" ? index + 1 : event.key === "ArrowUp" ? index - 1 : event.key === "Home" ? 0 : event.key === "End" ? options.length - 1 : null;
		if (next === null || options.length === 0) return;
		event.preventDefault();
		const target = options[Math.min(Math.max(next, 0), options.length - 1)];
		target?.focus();
		const path = target?.getAttribute("data-path");
		if (path) onSelect(path);
	};
	return (
		<div aria-label={t("workflow.changes.filesLabel")} className="mt-2.5 flex flex-col gap-0.5" onKeyDown={move} ref={listRef} role="listbox">
			{files.map((file) => {
				const selected = file.path === selectedPath;
				const comments = commentCounts[file.path] ?? 0;
				return (
					<Pressable
						aria-selected={selected}
						className={cn(
							"grid grid-cols-[auto_minmax(0,1fr)_auto_auto] items-center gap-2 rounded-lg px-2 py-1.5 text-sm outline-none focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring",
							selected && "bg-(--segmented-active)",
						)}
						data-path={file.path}
						key={file.path}
						onClick={() => onSelect(file.path)}
						role="option"
						tabIndex={selected || (!selectedPath && file === files[0]) ? 0 : -1}
					>
						<FileStatusChip status={file.status} />
						<Tooltip>
							<TooltipTrigger asChild>
								<span className="min-w-0 truncate font-mono text-xs" style={{ direction: "rtl", textAlign: "left" }}>
									<bdi>{file.path}</bdi>
								</span>
							</TooltipTrigger>
							<TooltipContent>{file.path}</TooltipContent>
						</Tooltip>
						{comments > 0 ? <span className="whitespace-nowrap text-[11px] text-(--sb-coral)">{t("workflow.changes.comments", { count: comments })}</span> : <span />}
						<LineCounts additions={file.additions} deletions={file.deletions} />
					</Pressable>
				);
			})}
		</div>
	);
}
