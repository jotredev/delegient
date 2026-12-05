/**
 * The composer's suggestion list.
 *
 * Presentation only: it renders ranked rows and reports clicks. Which rows exist,
 * which is highlighted, and what a selection inserts are all decided by the
 * composer, so the keyboard and the mouse cannot disagree about what is selected.
 *
 * Not a Popover or a Command: both want focus. The editor must keep it — the user
 * is still typing, and every keystroke has to reach the field and re-filter the
 * list. So this is a plain positioned panel wired to the editor's own key
 * handling, following the listbox pattern (`aria-activedescendant` on the input
 * rather than a focus move).
 */

import { useEffect, useRef } from "react";
import { useTranslation } from "react-i18next";
import { BookOpen, Bot, CornerDownLeft, Loader2, Terminal } from "@/components/app-icons";
import { useEdgeFade } from "../../hooks/useEdgeFade";
import { cn } from "../../lib/utils";
import { PersonAvatar, TeamTile } from "../teams/TeamVisuals";
import { Pressable } from "../ui/pressable";
import { WorkspaceEntryIcon } from "../WorkspaceEntryIcon";
import type { Suggestion, TriggerKind } from "./composerSuggest";

export function ComposerSuggestMenu({
	id,
	kind,
	items,
	highlighted,
	onHighlight,
	onPick,
	truncated,
	loadingNote,
}: {
	/** Shared with the editor's `aria-controls`, so the pairing is announced. */
	id: string;
	kind: TriggerKind;
	items: Suggestion[];
	highlighted: number;
	onHighlight?: (index: number) => void;
	onPick: (value: string) => void;
	/** The candidate list was capped by the daemon, so it is not exhaustive. */
	truncated?: boolean;
	/**
	 * More candidates are still on their way. Shown as a quiet line, not a row, so
	 * it can stand alone while nothing matches yet without taking Enter.
	 */
	loadingNote?: string;
}) {
	const { t } = useTranslation();
	const list = useRef<HTMLUListElement>(null);
	const previousHighlighted = useRef(highlighted);
	const pointedIndex = useRef<number | null>(null);
	// The list unmounts while nothing matches, so the fade reattaches when it returns.
	useEdgeFade(list, "y", [items.length === 0]);

	// Keep the highlighted row visible when it moves by keyboard past the edge of
	// the scroll area.
	useEffect(() => {
		const previous = previousHighlighted.current;
		previousHighlighted.current = highlighted;
		const pointed = pointedIndex.current;
		pointedIndex.current = null;
		if (pointed === highlighted) return;
		// Index zero is visible whenever the menu opens or its results re-rank.
		// Calling scrollIntoView for it forced a synchronous layout on every typed
		// character, which made `/` and `@` suggestions hitch the composer. It
		// still needs a scroll when filtering reset a keyboard selection to zero.
		if (highlighted === 0 && previous === 0 && (list.current?.scrollTop ?? 0) <= 1) return;
		const row = list.current?.querySelector<HTMLElement>(`[data-index="${highlighted}"]`);
		row?.scrollIntoView({ block: "nearest" });
	}, [highlighted, items]);

	if (items.length === 0 && !loadingNote) return null;

	const renderOption = (item: Suggestion, index: number) => {
		const active = index === highlighted;
		const badge = displayBadge(item.badge, t("chat.slash.appCommand"));
		const SlashIcon = item.slashKind === "skill" ? BookOpen : item.slashKind === "command" ? Terminal : Bot;
		return (
			<Pressable
				tabIndex={-1}
				role="option"
				id={`${id}-option-${index}`}
				aria-selected={active}
				onClick={() => onPick(item.value)}
				onPointerMove={(event) => {
					if (kind !== "skill" || active || event.pointerType === "touch" || !onHighlight) return;
					pointedIndex.current = index;
					onHighlight(index);
				}}
				className={cn(
					"flex w-full items-center gap-2 text-start text-xs text-muted-foreground outline-none",
					kind === "skill"
						? "min-h-11 gap-2.5 rounded-(--radius-control) px-2.5 py-1.5 transition-colors motion-reduce:transition-none"
						: "h-8 rounded-sm px-2 !transition-none",
					active
						? cn("text-foreground", kind === "skill" ? "bg-(--list-row-active)" : "bg-interactive-active")
						: cn("bg-transparent", kind === "file" && "hover:bg-interactive-hover hover:text-foreground"),
				)}
			>
				{item.mention ? (
					<span aria-hidden="true" className="flex shrink-0 items-center">
						{item.mention.kind === "person"
							? <PersonAvatar name={item.mention.name} size="xs" />
							: <TeamTile name={item.mention.name} size="xs" />}
					</span>
				) : kind === "file" ? <WorkspaceEntryIcon kind="file" name={item.label} /> : (
					<span aria-hidden="true" className="grid size-7 shrink-0 place-items-center rounded-(--radius-control) bg-(--flyout-accent)">
						<SlashIcon className="size-4" />
					</span>
				)}
				<span className={cn("flex min-w-0 flex-1", kind === "skill" ? "flex-col gap-0.5" : "items-baseline gap-2")}>
					<span
						className={cn(
							"truncate",
							kind === "skill" ? "font-medium leading-4 text-foreground" : item.detail ? "max-w-3/5 shrink-0" : "min-w-0",
						)}
					>
						{item.label}
					</span>
					{item.detail ? (
						<span
							className="min-w-0 flex-1 truncate text-caption leading-4 text-muted-foreground"
							title={kind === "skill" ? item.detail : undefined}
						>
							{item.detail}
						</span>
					) : null}
				</span>
				{badge ? <span className="shrink-0 text-micro text-muted-foreground">{badge}</span> : null}
				{item.slashCategory && !item.section ? (
					<span className="shrink-0 rounded-(--radius-control) bg-(--flyout-accent) px-1.5 py-0.5 text-caption text-muted-foreground">
						{item.slashCategory}
					</span>
				) : null}
				{active ? (
					<span
						aria-label="Press Tab or Enter to insert"
						className="flex shrink-0 items-center text-muted-foreground"
					>
						<CornerDownLeft aria-hidden="true" className="size-3" />
					</span>
				) : null}
			</Pressable>
		);
	};

	return (
		<div
			className={cn(
				"absolute bottom-full left-0 z-overlay mb-1.5 flex w-full flex-col overflow-hidden text-popover-foreground",
				kind === "skill"
					? "max-w-lg rounded-(--radius-group) bg-(--flyout) p-1.5 shadow-(--shadow-flyout) duration-150 motion-safe:animate-in motion-safe:fade-in motion-safe:slide-in-from-bottom-1"
					: "max-w-md rounded-lg border border-(--color-border-overlay) bg-overlay p-1 shadow-(--shadow-popover)",
			)}
			data-composer-suggest-menu=""
			data-telemetry-surface={kind === "skill" ? "slash_menu" : "mention_menu"}
			// The composer owns the keyboard; a pointerdown here must not pull focus
			// out of the textarea on its way to the click.
			onMouseDown={(event) => event.preventDefault()}
		>
			{items.length > 0 ? (
				<ul
					ref={list}
					id={id}
					role="listbox"
					// Rows are 32px, so the edge fade is short enough to leave a row readable.
					// The scroll padding keeps a keyboard-highlighted row clear of it.
					className={cn(
						"model-menu-scroll edge-fade flex scroll-py-4 flex-col overflow-y-auto overscroll-contain [--edge-fade-size:16px]",
						kind === "skill" ? "max-h-[min(22rem,42dvh)] gap-0.5" : "max-h-64",
					)}
				>
					{menuGroups(items).map((group) => group.section ? (
						// A section is a group named for screen readers; its visible title says the same.
						<li key={`section:${group.start}`} role="presentation">
							<ul aria-label={group.section} className={cn("flex flex-col", kind === "skill" && "gap-0.5")} role="group">
								<li
									aria-hidden="true"
									className={cn("px-2 pt-1.5 pb-1 text-caption text-muted-foreground", kind === "skill" && "px-2.5 font-medium", group.start > 0 && "mt-1")}
									data-suggest-section=""
									role="presentation"
								>
									{group.section}
								</li>
								{group.items.map((item, offset) => (
									<li key={item.value} data-index={group.start + offset} role="presentation">
										{renderOption(item, group.start + offset)}
									</li>
								))}
							</ul>
						</li>
					) : group.items.map((item, offset) => (
						<li key={item.value} data-index={group.start + offset} role="presentation">
							{renderOption(item, group.start + offset)}
						</li>
					)))}
				</ul>
			) : null}

			{loadingNote ? (
				<p
					role="status"
					className={cn(
						"flex h-8 items-center gap-2 px-2 text-xs text-muted-foreground",
						items.length > 0 && "mt-1 border-t border-border",
					)}
				>
					<Loader2 aria-hidden="true" className="size-3 shrink-0 animate-spin" />
					{loadingNote}
				</p>
			) : null}

			{truncated ? (
				// Said out loud rather than letting a capped list read as the whole
				// worktree: a file that is missing because of the cap looks identical to
				// one that does not exist.
				<p className="mt-1 border-t border-border px-2 pt-1.5 pb-0.5 text-micro text-muted-foreground">
					Showing part of a large worktree — type more to narrow it.
				</p>
			) : null}
		</div>
	);
}

function displayBadge(badge: string | undefined, appCommandLabel: string): string | undefined {
	if (!badge || badge.toLowerCase() === "agent") return undefined;
	return badge.toLowerCase() === "ao" ? appCommandLabel : badge;
}

/** Runs of items under one section title (none for an untitled run), each with where it starts. */
function menuGroups<T extends { section?: string }>(items: readonly T[]): Array<{ section?: string; start: number; items: T[] }> {
	const groups: Array<{ section?: string; start: number; items: T[] }> = [];
	items.forEach((item, index) => {
		const last = groups.at(-1);
		if (last && last.section === item.section) last.items.push(item);
		else groups.push({ section: item.section, start: index, items: [item] });
	});
	return groups;
}
