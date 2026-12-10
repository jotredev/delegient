import { useTranslation } from "react-i18next";
import { ChevronDown, GitCommitHorizontal } from "@/components/app-icons";
import { formatTimeCompact } from "../../../lib/format-time";
import { filesFor, selectionTotals, uncommittedSummary, type ChangesData, type ChangesSelection } from "../../../lib/workflow-panel-model";
import { DropdownMenu, DropdownMenuContent, DropdownMenuRadioGroup, DropdownMenuRadioItem, DropdownMenuTrigger } from "../../ui/dropdown-menu";

const valueOf = (selection: ChangesSelection) => (selection.kind === "commit" ? `commit:${selection.sha}` : selection.kind);
const selectionOf = (value: string): ChangesSelection =>
	value === "all" ? { kind: "all" } : value === "uncommitted" ? { kind: "uncommitted" } : { kind: "commit", sha: value.slice("commit:".length) };

const short = (sha: string) => sha.slice(0, 7);

/** «Todos los cambios», each commit, and «Sin commit» when there is work not yet committed. */
export function CommitPicker({ data, value, onChange }: { data: ChangesData; value: ChangesSelection; onChange: (selection: ChangesSelection) => void }) {
	const { t } = useTranslation();
	const wip = uncommittedSummary(data);
	const totals = (selection: ChangesSelection) => {
		const { files, additions, deletions } = selectionTotals(filesFor(data, selection));
		return t("workflow.changes.filesTotals", { files, additions, deletions });
	};
	const current = value.kind === "commit" ? data.history.commits.find((commit) => commit.sha === value.sha) : undefined;
	const label =
		value.kind === "all" ? (
			<>
				{t("workflow.changes.all")} <span className="text-muted-foreground">· {t("workflow.changes.commitsCount", { count: data.history.commits.length })}</span>
			</>
		) : value.kind === "uncommitted" ? (
			t("workflow.changes.uncommitted")
		) : (
			<>
				<span className="font-mono text-xs text-(--sb-blue)">{short(value.sha)}</span> {current?.subject}
			</>
		);
	return (
		<DropdownMenu>
			<DropdownMenuTrigger asChild>
				<button
					aria-label={t("workflow.changes.pickerLabel")}
					className="flex h-10 w-full cursor-pointer items-center gap-2 rounded-[11px] bg-(--segmented) px-3 text-left text-[13.5px] font-medium text-foreground outline-none focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring"
					data-testid="commit-picker"
					type="button"
				>
					<GitCommitHorizontal aria-hidden="true" className="size-4 shrink-0" />
					<span className="min-w-0 flex-1 truncate">{label}</span>
					<ChevronDown aria-hidden="true" className="size-4 shrink-0 text-muted-foreground" />
				</button>
			</DropdownMenuTrigger>
			<DropdownMenuContent align="start" className="max-h-[360px] w-(--radix-dropdown-menu-trigger-width) min-w-72">
				<DropdownMenuRadioGroup onValueChange={(next) => onChange(selectionOf(next))} value={valueOf(value)}>
					<DropdownMenuRadioItem className="h-auto items-start py-2" value="all">
						<span className="flex min-w-0 flex-col gap-0.5">
							<span>{t("workflow.changes.all")}</span>
							<span className="text-xs text-muted-foreground">{totals({ kind: "all" })}</span>
						</span>
					</DropdownMenuRadioItem>
					{data.history.commits.map((commit) => (
						<DropdownMenuRadioItem className="h-auto items-start py-2" key={commit.sha} value={`commit:${commit.sha}`}>
							<span className="flex min-w-0 flex-col gap-0.5">
								<span className="truncate">
									<span className="font-mono text-xs text-(--sb-blue)">{short(commit.sha)}</span> {commit.subject}
								</span>
								<span className="text-xs text-muted-foreground">
									{formatTimeCompact(commit.timestamp)} · {totals({ kind: "commit", sha: commit.sha })}
								</span>
							</span>
						</DropdownMenuRadioItem>
					))}
					{wip ? (
						<DropdownMenuRadioItem className="h-auto items-start py-2" value="uncommitted">
							<span className="flex min-w-0 flex-col gap-0.5">
								<span>{t("workflow.changes.uncommitted")}</span>
								<span className="text-xs text-muted-foreground">{totals({ kind: "uncommitted" })}</span>
							</span>
						</DropdownMenuRadioItem>
					) : null}
				</DropdownMenuRadioGroup>
			</DropdownMenuContent>
		</DropdownMenu>
	);
}

