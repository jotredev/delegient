import * as React from "react";
import { ChevronDownIcon, ChevronUpIcon } from "@/components/app-icons";
import { Select as SelectPrimitive } from "radix-ui";

import { cn } from "@/lib/utils";
import { PIECE_FILL_CLASS } from "./button";
import { OPTION_MENU_LABEL, OPTION_MENU_ROW, OPTION_MENU_SURFACE } from "./option-menu";

function Select({ ...props }: React.ComponentProps<typeof SelectPrimitive.Root>) {
	return <SelectPrimitive.Root data-slot="select" {...props} />;
}

function SelectGroup({ ...props }: React.ComponentProps<typeof SelectPrimitive.Group>) {
	return <SelectPrimitive.Group data-slot="select-group" {...props} />;
}

function SelectValue({ ...props }: React.ComponentProps<typeof SelectPrimitive.Value>) {
	return <SelectPrimitive.Value data-slot="select-value" {...props} />;
}

function SelectTrigger({
	className,
	size = "default",
	children,
	...props
}: React.ComponentProps<typeof SelectPrimitive.Trigger> & {
	size?: "sm" | "default" | "auto";
}) {
	return (
		<SelectPrimitive.Trigger
			data-slot="select-trigger"
			data-size={size}
			className={cn(
				PIECE_FILL_CLASS,
				"flex w-fit items-center justify-between gap-2 rounded-(--radius-control) border-0 px-3 text-sm whitespace-nowrap transition-[color,background-color,transform] duration-[120ms] ease-out outline-none focus-visible:ring-2 focus-visible:ring-(--ring) active:scale-[0.98] motion-reduce:transition-none motion-reduce:active:scale-100 disabled:cursor-not-allowed disabled:opacity-50 aria-invalid:ring-2 aria-invalid:ring-destructive data-[placeholder]:text-muted-foreground data-[size=default]:h-9 data-[size=sm]:h-8 *:data-[slot=select-value]:line-clamp-1 *:data-[slot=select-value]:flex *:data-[slot=select-value]:items-center *:data-[slot=select-value]:gap-2 [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*='size-'])]:size-icon-base [&_svg:not([class*='text-'])]:text-muted-foreground",
				className,
			)}
			{...props}
		>
			{children}
			<SelectPrimitive.Icon asChild>
				<ChevronDownIcon className="size-icon-base opacity-50" />
			</SelectPrimitive.Icon>
		</SelectPrimitive.Trigger>
	);
}

/**
 * The list opens as the app's option menu: the same panel, rows and label as
 * OptionMenu, sized to its entries and anchored under the trigger. Radix Select
 * stays underneath for form values, `required`, typeahead and the
 * combobox/option roles.
 */
function SelectContent({
	className,
	children,
	position = "popper",
	side = "bottom",
	align = "start",
	sideOffset = 6,
	showScrollButtons = false,
	...props
}: React.ComponentProps<typeof SelectPrimitive.Content> & { showScrollButtons?: boolean }) {
	return (
		<SelectPrimitive.Portal>
			<SelectPrimitive.Content
				data-slot="select-content"
				data-browser-native-overlay="true"
				className={cn(
					"z-overlay",
					OPTION_MENU_SURFACE,
					// The viewport scrolls, so the panel itself must not.
					"overflow-hidden! p-0! max-h-[min(var(--size-select-menu-max),var(--radix-select-content-available-height))]!",
					"origin-(--radix-select-content-transform-origin)",
					"data-[state=open]:animate-popover-in data-[state=closed]:animate-popover-out",
					className,
				)}
				position={position}
				side={side}
				align={align}
				sideOffset={sideOffset}
				collisionPadding={16}
				{...props}
			>
				{showScrollButtons ? <SelectScrollUpButton /> : null}
				<SelectPrimitive.Viewport className="model-menu-scroll flex flex-col gap-0.5 p-1.5">
					{children}
				</SelectPrimitive.Viewport>
				{showScrollButtons ? <SelectScrollDownButton /> : null}
			</SelectPrimitive.Content>
		</SelectPrimitive.Portal>
	);
}

function SelectLabel({ className, ...props }: React.ComponentProps<typeof SelectPrimitive.Label>) {
	return <SelectPrimitive.Label data-slot="select-label" className={cn(OPTION_MENU_LABEL, className)} {...props} />;
}

function SelectItem({ className, children, ...props }: React.ComponentProps<typeof SelectPrimitive.Item>) {
	return (
		<SelectPrimitive.Item
			data-slot="select-item"
			className={cn(
				OPTION_MENU_ROW,
				"select-none data-[state=checked]:text-foreground data-[state=checked]:before:bg-(--menu-row-hover) data-[disabled]:pointer-events-none data-[disabled]:opacity-50",
				"[&_svg]:pointer-events-none [&_svg]:shrink-0",
				// The panel stops at the option menu's width, so a long label ends in an ellipsis.
				"[&>span]:min-w-0 [&>span]:truncate",
				className,
			)}
			{...props}
		>
			<SelectPrimitive.ItemText>{children}</SelectPrimitive.ItemText>
		</SelectPrimitive.Item>
	);
}

function SelectSeparator({ className, ...props }: React.ComponentProps<typeof SelectPrimitive.Separator>) {
	return (
		<SelectPrimitive.Separator
			data-slot="select-separator"
			className={cn("pointer-events-none mx-3 my-1 h-px bg-[color-mix(in_srgb,var(--border)_50%,transparent)]", className)}
			{...props}
		/>
	);
}

function SelectScrollUpButton({ className, ...props }: React.ComponentProps<typeof SelectPrimitive.ScrollUpButton>) {
	return (
		<SelectPrimitive.ScrollUpButton
			data-slot="select-scroll-up-button"
			className={cn("flex cursor-default items-center justify-center py-1", className)}
			{...props}
		>
			<ChevronUpIcon className="size-icon-base" />
		</SelectPrimitive.ScrollUpButton>
	);
}

function SelectScrollDownButton({
	className,
	...props
}: React.ComponentProps<typeof SelectPrimitive.ScrollDownButton>) {
	return (
		<SelectPrimitive.ScrollDownButton
			data-slot="select-scroll-down-button"
			className={cn("flex cursor-default items-center justify-center py-1", className)}
			{...props}
		>
			<ChevronDownIcon className="size-icon-base" />
		</SelectPrimitive.ScrollDownButton>
	);
}

export {
	Select,
	SelectContent,
	SelectGroup,
	SelectItem,
	SelectLabel,
	SelectScrollDownButton,
	SelectScrollUpButton,
	SelectSeparator,
	SelectTrigger,
	SelectValue,
};
