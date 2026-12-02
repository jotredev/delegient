// Shared visual recipe for Radix action menus. Keep context and dropdown menus
// on this one surface so a menu opened with a right-click cannot drift from the
// equivalent trigger menu.
export const actionMenuContentClass =
	"z-overlay min-w-[10rem] overflow-hidden rounded-(--radius-group) bg-(--flyout) p-1.5 text-popover-foreground flex flex-col gap-0.5";

export const actionMenuItemClass =
	"action-menu-item relative flex min-h-9 py-1.5 cursor-default select-none items-center gap-3 rounded-(--radius-row) px-3 text-control outline-none text-foreground focus:bg-(--menu-row-hover) data-[disabled]:pointer-events-none data-[disabled]:opacity-50 [&_svg]:size-icon-lg [&_svg]:shrink-0";

/** Red text and icon for an item that ends or removes something, kept red on focus. */
export const actionMenuDestructiveItemClass =
	"text-destructive focus:text-destructive [&_svg]:text-destructive focus:[&_svg]:text-destructive";

export const actionMenuLabelClass = "px-3 py-1.5 text-micro tracking-wide text-passive";
/** Groups split by a hair more space than rows (4px against 2px), never by a line (DESIGN.md). */
export const actionMenuSeparatorClass = "my-0 h-0 bg-transparent";
