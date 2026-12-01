// Shared visual recipe for Radix action menus. Keep context and dropdown menus
// on this one surface so a menu opened with a right-click cannot drift from the
// equivalent trigger menu.
export const actionMenuContentClass =
	"z-overlay min-w-[10rem] overflow-hidden rounded-(--radius-group) bg-(--flyout) p-1.5 text-popover-foreground flex flex-col gap-0.5";

export const actionMenuItemClass =
	"action-menu-item relative flex min-h-9 py-1.5 cursor-default select-none items-center gap-3 rounded-(--radius-row) px-3 text-control outline-none transition-col text-muted-foreground focus:bg-(--menu-row-hover) focus:text-foreground data-[disabled]:pointer-events-none data-[disabled]:opacity-50 [&_svg]:size-icon-lg [&_svg]:shrink-0 [&_svg]:text-muted-foreground focus:[&_svg]:text-foreground";

/** Red text and icon for an item that ends or removes something, kept red on focus. */
export const actionMenuDestructiveItemClass =
	"text-destructive focus:text-destructive [&_svg]:text-destructive focus:[&_svg]:text-destructive";

export const actionMenuLabelClass = "px-3 py-1.5 text-micro tracking-wide text-passive";
export const actionMenuSeparatorClass = "mx-3 my-1 h-px bg-[color-mix(in_srgb,var(--border)_50%,transparent)]";
