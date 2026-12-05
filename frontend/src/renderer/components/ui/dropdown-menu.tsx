import { useCallback, useContext, useState, createContext } from "react";
import { Check, ChevronRight } from "@/components/app-icons";
import { DropdownMenu as DropdownMenuPrimitive } from "radix-ui";
import { cn } from "../../lib/utils";
import { composeMenuCloseAutoFocus, ShieldOutsideClick, skipFocusHopToSibling, swallowClickAfter, useCloseWhenFrameFocused, useMenuReturnTarget } from "./menu-focus";
import {
	actionMenuContentClass,
	actionMenuDestructiveItemClass,
	actionMenuItemClass,
	actionMenuLabelClass,
	actionMenuSeparatorClass,
} from "./menu-styles";

/**
 * Not modal by default. A modal menu locks scrolling (a stylesheet added and removed)
 * and turns off pointer events on <body>; either restyles every element on the page
 * when the menu opens and again when it closes. Unless `modal` is passed, an outside
 * click still only closes the menu, as a modal one's would.
 *
 * A click in a framed page (an artifact preview, a browser view) never reaches
 * this document, so it also closes the menu when such a frame takes focus.
 */
/**
 * Menus are non-modal by default. Inside a modal dialog that leaves them
 * outside the dialog's scroll lock (they portal to the body), so the wheel
 * never scrolls them; a dialog provides `true` here to make its menus modal.
 */
export const MenuModalDefaultContext = createContext(false);

export function DropdownMenu({ modal, open: openProp, defaultOpen = false, onOpenChange, ...props }: React.ComponentProps<typeof DropdownMenuPrimitive.Root>) {
	const modalDefault = useContext(MenuModalDefaultContext);
	const [uncontrolledOpen, setUncontrolledOpen] = useState(defaultOpen);
	const controlled = openProp !== undefined;
	const open = controlled ? openProp : uncontrolledOpen;
	const setOpen = useCallback((next: boolean) => {
		if (!controlled) setUncontrolledOpen(next);
		onOpenChange?.(next);
	}, [controlled, onOpenChange]);
	useCloseWhenFrameFocused(open, () => setOpen(false));
	return (
		<ShieldOutsideClick.Provider value={modal === undefined && !modalDefault}>
			<DropdownMenuPrimitive.Root modal={modal ?? modalDefault} open={open} onOpenChange={setOpen} {...props} />
		</ShieldOutsideClick.Provider>
	);
}
export const DropdownMenuTrigger = DropdownMenuPrimitive.Trigger;
export const DropdownMenuGroup = DropdownMenuPrimitive.Group;
export const DropdownMenuPortal = DropdownMenuPrimitive.Portal;

export function DropdownMenuContent({
	className,
	onCloseAutoFocus,
	portalContainer,
	sideOffset = 6,
	onPointerDownOutside,
	onContextMenu,
	...props
}: React.ComponentProps<typeof DropdownMenuPrimitive.Content> & {
	portalContainer?: React.ComponentProps<typeof DropdownMenuPrimitive.Portal>["container"];
}) {
	const rememberReturnTarget = useMenuReturnTarget<HTMLDivElement>();
	const shield = useContext(ShieldOutsideClick);
	return (
		<DropdownMenuPrimitive.Portal container={portalContainer}>
			<DropdownMenuPrimitive.Content
				ref={rememberReturnTarget}
				onCloseAutoFocus={composeMenuCloseAutoFocus(onCloseAutoFocus)}
				onPointerDownOutside={(event) => {
					onPointerDownOutside?.(event);
					if (shield) swallowClickAfter(event);
				}}
				onContextMenu={(event) => {
					onContextMenu?.(event);
					// Portals bubble React events up the component tree; keep a right-click
					// here from opening the context menu of a row that renders this menu.
					event.stopPropagation();
				}}
				sideOffset={sideOffset}
				className={cn(
					actionMenuContentClass,
					"origin-(--radix-dropdown-menu-content-transform-origin)",
					"data-[state=open]:animate-popover-in data-[state=closed]:animate-popover-out",
					className,
				)}
				{...props}
			/>
		</DropdownMenuPrimitive.Portal>
	);
}

export function DropdownMenuItem({
	className,
	inset,
	onPointerLeave,
	variant = "default",
	...props
}: React.ComponentProps<typeof DropdownMenuPrimitive.Item> & { inset?: boolean; variant?: "default" | "destructive" }) {
	return (
		<DropdownMenuPrimitive.Item
			className={cn(
				actionMenuItemClass,
				variant === "destructive" && actionMenuDestructiveItemClass,
				inset && "pl-8",
				className,
			)}
			onPointerLeave={(event) => {
				onPointerLeave?.(event);
				skipFocusHopToSibling(event);
			}}
			{...props}
		/>
	);
}

export const DropdownMenuRadioGroup = DropdownMenuPrimitive.RadioGroup;

/**
 * A single-choice row. The trailing check sits in a reserved slot so labels
 * never shift when the selection moves; picking a row closes the menu.
 */
export function DropdownMenuRadioItem({
	className,
	children,
	...props
}: React.ComponentProps<typeof DropdownMenuPrimitive.RadioItem>) {
	return (
		<DropdownMenuPrimitive.RadioItem className={cn(actionMenuItemClass, className)} {...props}>
			{children}
			<span className="ml-auto flex size-4 shrink-0 items-center justify-center">
				{/* ! because the row's [&_svg] colour outranks a plain utility. */}
				<DropdownMenuPrimitive.ItemIndicator className="flex">
					<Check aria-hidden="true" className="text-logo-accent!" />
				</DropdownMenuPrimitive.ItemIndicator>
			</span>
		</DropdownMenuPrimitive.RadioItem>
	);
}

/**
 * A multi-choice row with a trailing box drawn like {@link Checkbox}, in the same reserved column as a radio row's check. Radix closes
 * the menu on select; callers that toggle several rows in one visit call
 * `event.preventDefault()` in `onSelect`.
 */
export function DropdownMenuCheckboxItem({
	className,
	children,
	...props
}: React.ComponentProps<typeof DropdownMenuPrimitive.CheckboxItem>) {
	return (
		<DropdownMenuPrimitive.CheckboxItem className={cn(actionMenuItemClass, "group/checkbox-item", className)} {...props}>
			{children}
			{/* The row forces its icon size; the check fits the 18px box at 12px. */}
			<span
				aria-hidden="true"
				className="ml-auto flex size-[18px] shrink-0 items-center justify-center rounded-[6px] bg-foreground/10 group-data-[state=checked]/checkbox-item:bg-foreground [&_svg]:size-3! [&_svg]:text-background!"
			>
				<DropdownMenuPrimitive.ItemIndicator className="flex">
					<Check />
				</DropdownMenuPrimitive.ItemIndicator>
			</span>
		</DropdownMenuPrimitive.CheckboxItem>
	);
}

/**
 * An on/off setting as a menu row with a trailing switch, drawn like {@link Switch} but not a nested control, so the row
 * keeps `menuitemcheckbox` semantics. The menu stays open on toggle so the new
 * state is visible.
 */
export function DropdownMenuSwitchItem({
	checked,
	className,
	children,
	onSelect,
	...props
}: Omit<React.ComponentProps<typeof DropdownMenuPrimitive.CheckboxItem>, "checked"> & { checked: boolean }) {
	return (
		<DropdownMenuPrimitive.CheckboxItem
			checked={checked}
			className={cn(actionMenuItemClass, className)}
			onSelect={(event) => {
				event.preventDefault();
				onSelect?.(event);
			}}
			{...props}
		>
			{children}
			<span
				aria-hidden="true"
				data-slot="switch"
				data-state={checked ? "checked" : "unchecked"}
				className="relative ml-auto inline-flex h-4 w-8 shrink-0 items-center rounded-full bg-foreground/15 p-px transition-[background-color] duration-fast ease-out data-[state=checked]:bg-foreground motion-reduce:transition-none"
			>
				<span
					data-slot="switch-thumb"
					className={cn(
						"block size-3.5 rounded-full bg-background transition-transform duration-fast ease-out motion-reduce:transition-none",
						checked ? "translate-x-4" : "translate-x-0",
					)}
				/>
			</span>
		</DropdownMenuPrimitive.CheckboxItem>
	);
}

export function DropdownMenuLabel({
	className,
	inset,
	...props
}: React.ComponentProps<typeof DropdownMenuPrimitive.Label> & { inset?: boolean }) {
	return (
		<DropdownMenuPrimitive.Label
			className={cn(
				actionMenuLabelClass,
				inset && "pl-8",
				className,
			)}
			{...props}
		/>
	);
}

export function DropdownMenuSeparator({
	className,
	...props
}: React.ComponentProps<typeof DropdownMenuPrimitive.Separator>) {
	return <DropdownMenuPrimitive.Separator className={cn(actionMenuSeparatorClass, className)} {...props} />;
}

export function DropdownMenuShortcut({ className, ...props }: React.ComponentProps<"span">) {
	return <span data-slot="menu-shortcut" className={cn("ml-auto text-micro tracking-wide-md text-passive", className)} {...props} />;
}

export const DropdownMenuSub = DropdownMenuPrimitive.Sub;

/** A row that opens a side submenu; same row styling as DropdownMenuItem. */
export function DropdownMenuSubTrigger({
	className,
	children,
	...props
}: React.ComponentProps<typeof DropdownMenuPrimitive.SubTrigger>) {
	return (
		<DropdownMenuPrimitive.SubTrigger
			className={cn(actionMenuItemClass, "data-[state=open]:bg-(--menu-row-hover)", className)}
			{...props}
		>
			{children}
			<ChevronRight aria-hidden="true" className="ml-auto size-3.5 shrink-0 text-passive" />
		</DropdownMenuPrimitive.SubTrigger>
	);
}

/** The side panel a DropdownMenuSubTrigger opens; same surface as DropdownMenuContent. */
export function DropdownMenuSubContent({
	className,
	// Offsets are measured from the sub-trigger row, which sits inside the parent
	// menu's 6px padding: 12 leaves a visible 6px gap instead of the panels
	// touching, and -6 lines the submenu's first row up with the trigger.
	sideOffset = 12,
	alignOffset = -6,
	...props
}: React.ComponentProps<typeof DropdownMenuPrimitive.SubContent>) {
	return (
		<DropdownMenuPrimitive.Portal>
			<DropdownMenuPrimitive.SubContent
				alignOffset={alignOffset}
				sideOffset={sideOffset}
				className={cn(
					actionMenuContentClass,
					"origin-(--radix-dropdown-menu-content-transform-origin)",
					"data-[state=open]:animate-popover-in data-[state=closed]:animate-popover-out",
					className,
				)}
				{...props}
			/>
		</DropdownMenuPrimitive.Portal>
	);
}
