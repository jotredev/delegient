import { useId, type ReactNode } from "react";
import { ChevronRight, File, Folder, Pin } from "@/components/app-icons";
import { useTranslation } from "react-i18next";
import type { ArtifactRow } from "../lib/artifacts";
import { formatTimeCompact } from "../lib/format-time";
import { cn } from "../lib/utils";
import { artifactFileIcon, artifactFormat } from "./artifact-file-icon";
import { ArtifactShareMark } from "./ArtifactShareMark";
import { ArtifactSnapshotThumbnail } from "./ArtifactSnapshotThumbnail";
import { FolderIllustration } from "./FolderIllustration";
import { Checkbox } from "./ui/checkbox";
import { Pressable } from "./ui/pressable";
import "./illustrated-card.css";
import "./artifact-gallery-card.css";

/**
 * While the page is selecting, the card toggles its checkbox instead of
 * opening a preview. The checkbox is the control keyboard and screen-reader
 * users reach; the card is a larger target for the pointer.
 */
export type ArtifactCardSelection = {
	selected: boolean;
	/** Set when this person may not delete the file, with why. */
	disabledReason?: string;
	label: string;
	/**
	 * Which project, session and path the file belongs to. The card is hidden
	 * from assistive technology while selecting, so this describes the
	 * checkbox and tells same-named files apart.
	 */
	description: string;
	onToggle: () => void;
};

export function ArtifactGalleryCard({ row, context, projectName, pinned, onPreview, actions, previewLive = true, selection }: {
	row: ArtifactRow;
	context: string;
	projectName?: string;
	pinned?: boolean;
	onPreview: () => void;
	actions: ReactNode;
	previewLive?: boolean;
	selection?: ArtifactCardSelection;
}) {
	const { t } = useTranslation();
	const toggle = selection && !selection.disabledReason ? selection.onToggle : undefined;
	const descriptionId = useId();
	const formatId = `${descriptionId}-format`;
	const format = artifactFormat(row) ?? t("titlebar.file");
	const FormatIcon = artifactFileIcon(row);
	const gallery = projectName !== undefined;
	const updated = formatTimeCompact(row.updatedAt);
	const session = projectName && !row.shared && row.sessionTitle !== projectName ? row.sessionTitle : undefined;
	return (
		<li
			className={cn("illustrated-card artifact-card group relative", gallery && "artifact-gallery-tile", selection?.selected && "ring-2 ring-primary")}
			data-format={gallery ? format : undefined}
			onPointerMove={gallery && !selection ? (event) => {
				if (event.pointerType === "mouse") event.currentTarget.dataset.previewMotion = "active";
			} : undefined}
			onPointerLeave={gallery ? (event) => delete event.currentTarget.dataset.previewMotion : undefined}
		>
			{!gallery ? (
				<span className="pointer-events-none absolute inset-x-2 top-2 z-[1] block aspect-[16/9] overflow-hidden rounded-xl">
					{row.shared
						? <span className="flex size-full items-center justify-center bg-[var(--solid-muted,var(--muted))] text-muted-foreground"><File aria-hidden="true" className="size-6" /></span>
						: <ArtifactSnapshotThumbnail key={`${row.rawUrl}:${row.inlineUrl}:${row.updatedAt}`} row={row} previewLive={previewLive} />}
				</span>
			) : null}
			<Pressable
				className={cn(
					"illustrated-card-body size-full overflow-hidden rounded-(--radius-group) text-start focus-visible:ring-2 focus-visible:ring-ring/70",
					!gallery && "artifact-card__compact",
					selection?.disabledReason && "cursor-not-allowed",
				)}
				onClick={selection ? toggle : onPreview}
				aria-describedby={gallery ? formatId : undefined}
				title={selection?.disabledReason ?? [projectName, row.sessionTitle, row.path].filter(Boolean).join(" · ")}
				{...(selection ? { tabIndex: -1, "aria-hidden": true } : {})}
			>
				{gallery ? (
					<span aria-hidden="true" className="illustrated-card-stage illustrated-card-artwork artifact-gallery-tile__stage">
						<FolderIllustration icon={FormatIcon} />
						<span className="artifact-gallery-tile__format" id={formatId}>{format}</span>
					</span>
				) : <span aria-hidden="true" className="illustrated-card-stage aspect-[16/9]" />}
				<span className="illustrated-card-copy w-full">
					<span className="illustrated-card-title min-w-0">
						<span className={cn("min-w-0 flex-1", gallery ? "line-clamp-2 [overflow-wrap:anywhere]" : "truncate")}>{row.name}</span>
						{pinned ? <Pin role="img" aria-label={t("artifacts.pinned")} className="size-icon-xs shrink-0 text-muted-foreground" /> : null}
						{gallery && !selection ? <ChevronRight aria-hidden="true" className="illustrated-card-chevron size-icon-sm shrink-0 rtl:rotate-180" /> : null}
					</span>
					{projectName ? (
						<span className="flex min-w-0 items-center gap-1.5 text-caption leading-4 text-muted-foreground">
							<Folder aria-hidden="true" className="size-icon-xs shrink-0" />
							<span className={cn("truncate", session && "max-w-[45%] shrink-0")}>{projectName}</span>
							{session ? (
								<>
									<ChevronRight aria-hidden="true" className="size-icon-xs shrink-0 opacity-65 rtl:rotate-180" />
									<span className="truncate">{session}</span>
								</>
							) : null}
						</span>
					) : null}
					<span className="flex min-w-0 items-center gap-1.5 text-caption leading-4 text-muted-foreground">
						{context ? <span className="min-w-0 truncate">{context}</span> : null}
						{gallery && context && updated ? <span aria-hidden="true" className="opacity-60">·</span> : null}
						<ArtifactShareMark row={row} className="relative z-[2]" iconClassName="size-3" />
						<time dateTime={row.updatedAt} className="shrink-0 tabular-nums">{updated}</time>
					</span>
				</span>
			</Pressable>
			{selection ? <span id={descriptionId} className="sr-only">{selection.description}</span> : null}
			{selection ? (
				<Checkbox
					aria-describedby={descriptionId}
					aria-label={selection.label}
					checked={selection.selected}
					className="absolute start-4 top-4 z-2 size-5 rounded-[5px] border-foreground/40 bg-[var(--solid-bg-secondary,var(--color-bg-secondary))] shadow-sm transition-none duration-0 hover:border-foreground/70 data-[state=checked]:border-primary [&_svg]:size-3.5"
					disabled={Boolean(selection.disabledReason)}
					onCheckedChange={toggle}
					title={selection.disabledReason}
				/>
			) : null}
			{actions ? <div className={cn("absolute z-2 flex items-center gap-1", gallery ? "end-4 top-4" : "end-4 top-3")}>{actions}</div> : null}
		</li>
	);
}
