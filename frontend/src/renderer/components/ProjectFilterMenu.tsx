import { useRef, useState, type KeyboardEvent } from "react";
import { useTranslation } from "react-i18next";
import { ListFilter } from "@/components/app-icons";
import { projectKey, type ProjectSort } from "../lib/sidebar-order";
import { cn } from "../lib/utils";
import { useSidebarOrderStore } from "../stores/sidebar-order-store";
import type { WorkspaceSummary } from "../types/workspace";
import { Button } from "./ui/button";
import {
	DropdownMenu,
	DropdownMenuCheckboxItem,
	DropdownMenuContent,
	DropdownMenuGroup,
	DropdownMenuItem,
	DropdownMenuLabel,
	DropdownMenuRadioGroup,
	DropdownMenuRadioItem,
	DropdownMenuSeparator,
	DropdownMenuTrigger,
} from "./ui/dropdown-menu";
import { Input } from "./ui/input";
import { Tooltip, TooltipContent, TooltipTrigger } from "./ui/tooltip";

export type ProjectFilterGroup = {
	/** The computer's name; absent while there is only this one. */
	label?: string;
	key: string;
	projects: readonly WorkspaceSummary[];
};

const SORTS: readonly ProjectSort[] = ["manual", "activity", "name"];
const SORT_LABELS = {
	manual: "sidebar.filter.sortManual",
	activity: "sidebar.filter.sortActivity",
	name: "sidebar.filter.sortName",
} as const;

/** The Projects header's filter button: which projects show, and in what order. */
export function ProjectFilterMenu({ groups }: { groups: readonly ProjectFilterGroup[] }) {
	const { t } = useTranslation();
	const hiddenKeys = useSidebarOrderStore((state) => state.hiddenProjectKeys);
	const setHiddenKeys = useSidebarOrderStore((state) => state.setHiddenProjectKeys);
	const filters = useSidebarOrderStore((state) => state.projectFilters);
	const setFilters = useSidebarOrderStore((state) => state.setProjectFilters);
	const sort = useSidebarOrderStore((state) => state.projectSort);
	const setSort = useSidebarOrderStore((state) => state.setProjectSort);
	const [query, setQuery] = useState("");
	const searchRef = useRef<HTMLInputElement>(null);
	// Rows stay where they were when the menu opened, so activity never moves one under the pointer.
	const [openOrder, setOpenOrder] = useState<readonly string[]>([]);
	const place = (project: WorkspaceSummary) => {
		const index = openOrder.indexOf(projectKey(project));
		return index === -1 ? openOrder.length : index;
	};

	const hidden = new Set(hiddenKeys);
	const keys = groups.flatMap((group) => group.projects.map(projectKey));
	const activeCount = Number(filters.needsReply) + Number(filters.activeOnly) + Number(keys.some((key) => hidden.has(key)));
	const label = activeCount > 0 ? t("sidebar.filter.buttonActive", { count: activeCount }) : t("sidebar.filter.button");

	const needle = query.trim().toLocaleLowerCase();
	const shownGroups = groups
		.map((group) => ({
			...group,
			projects: group.projects.filter((project) => project.name.toLocaleLowerCase().includes(needle)).sort((a, b) => place(a) - place(b)),
		}))
		.filter((group) => group.projects.length > 0);
	const firstKey = shownGroups[0] && projectKey(shownGroups[0].projects[0]);

	// Arrows move between rows only, so the first row under the search has to lead back to it.
	const backToSearch = (event: KeyboardEvent) => {
		if (event.key !== "ArrowUp") return;
		event.preventDefault();
		event.stopPropagation();
		searchRef.current?.focus();
	};
	const setShown = (key: string, shown: boolean) =>
		setHiddenKeys(shown ? hiddenKeys.filter((item) => item !== key) : [...hiddenKeys, key]);
	// Keys of projects not listed now (a computer not loaded yet) stay hidden.
	const showOnly = (key: string) => setHiddenKeys([...new Set([...hiddenKeys, ...keys])].filter((item) => item !== key));

	// The search field owns its keys, so the menu's type-ahead never takes them.
	const onSearchKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
		if (event.key === "Escape") return;
		event.stopPropagation();
		if (event.key !== "ArrowDown" && !(event.key === "Tab" && !event.shiftKey)) return;
		event.preventDefault();
		event.currentTarget.closest('[role="menu"]')?.querySelector<HTMLElement>('[role^="menuitem"]')?.focus();
	};

	return (
		<DropdownMenu
			onOpenChange={(open) => {
				if (!open) return;
				setQuery("");
				setOpenOrder(keys);
			}}
		>
			<Tooltip>
				<TooltipTrigger asChild>
					<DropdownMenuTrigger asChild>
						<Button
							aria-label={label}
							className={cn(activeCount > 0 && "relative")}
							data-active={activeCount > 0 || undefined}
							size="icon-xs"
							type="button"
							variant="quiet"
						>
							<ListFilter className="size-icon-sm" aria-hidden="true" />
							{activeCount > 0 ? (
								<span aria-hidden="true" className="absolute -top-1 -right-1 flex size-3.5 items-center justify-center rounded-full bg-foreground text-[9px] leading-none font-semibold text-background tabular-nums">
									{activeCount}
								</span>
							) : null}
						</Button>
					</DropdownMenuTrigger>
				</TooltipTrigger>
				<TooltipContent>{label}</TooltipContent>
			</Tooltip>
			<DropdownMenuContent align="start" className="max-h-(--radix-dropdown-menu-content-available-height) w-64 overflow-y-auto" side="right">
				<DropdownMenuLabel>{t("sidebar.filter.visibleProjects")}</DropdownMenuLabel>
				<Input
					aria-label={t("sidebar.filter.search")}
					autoFocus
					className="mb-1 shrink-0"
					onChange={(event) => setQuery(event.target.value)}
					onKeyDown={onSearchKeyDown}
					placeholder={t("sidebar.filter.search")}
					ref={searchRef}
					value={query}
				/>
				<div className="flex max-h-64 shrink-0 flex-col gap-0.5 overflow-y-auto">
					{shownGroups.map((group) => (
						<DropdownMenuGroup aria-label={group.label} className="flex flex-col gap-0.5" key={group.key}>
							{group.label ? <DropdownMenuLabel className="truncate">{group.label}</DropdownMenuLabel> : null}
							{group.projects.map((project) => {
								const key = projectKey(project);
								return (
									<div className="group/filter-row relative" key={key}>
										<DropdownMenuCheckboxItem
											checked={!hidden.has(key)}
											className="min-w-0"
											onCheckedChange={(shown) => setShown(key, shown === true)}
											onKeyDown={key === firstKey ? backToSearch : undefined}
											onSelect={(event) => event.preventDefault()}
										>
											<span className="truncate">{project.name}</span>
										</DropdownMenuCheckboxItem>
										<DropdownMenuItem
											aria-label={t("sidebar.filter.onlyNamed", { name: project.name })}
											className="absolute top-1/2 right-10 min-h-7 -translate-y-1/2 bg-(--flyout) px-2 py-0 text-xs text-muted-foreground opacity-0 focus:opacity-100 group-hover/filter-row:opacity-100 group-focus-within/filter-row:opacity-100"
											onSelect={(event) => {
												event.preventDefault();
												showOnly(key);
											}}
										>
											{t("sidebar.filter.only")}
										</DropdownMenuItem>
									</div>
								);
							})}
						</DropdownMenuGroup>
					))}
				</div>
				<DropdownMenuItem
					onKeyDown={firstKey === undefined ? backToSearch : undefined}
					onSelect={(event) => {
						event.preventDefault();
						setHiddenKeys([]);
					}}
				>
					{t("sidebar.filter.showAll")}
				</DropdownMenuItem>
				<DropdownMenuSeparator />
				<DropdownMenuLabel>{t("sidebar.filter.quickFilters")}</DropdownMenuLabel>
				<DropdownMenuCheckboxItem
					checked={filters.needsReply}
					onCheckedChange={(checked) => setFilters({ ...filters, needsReply: checked === true })}
					onSelect={(event) => event.preventDefault()}
				>
					{t("sidebar.filter.needsReply")}
				</DropdownMenuCheckboxItem>
				<DropdownMenuCheckboxItem
					checked={filters.activeOnly}
					onCheckedChange={(checked) => setFilters({ ...filters, activeOnly: checked === true })}
					onSelect={(event) => event.preventDefault()}
				>
					{t("sidebar.filter.activeOnly")}
				</DropdownMenuCheckboxItem>
				<DropdownMenuSeparator />
				<DropdownMenuLabel>{t("sidebar.filter.order")}</DropdownMenuLabel>
				<DropdownMenuRadioGroup onValueChange={(value) => setSort(value as ProjectSort)} value={sort}>
					{SORTS.map((value) => (
						<DropdownMenuRadioItem key={value} value={value}>
							{t(SORT_LABELS[value])}
						</DropdownMenuRadioItem>
					))}
				</DropdownMenuRadioGroup>
			</DropdownMenuContent>
		</DropdownMenu>
	);
}
