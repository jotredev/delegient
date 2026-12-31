import * as React from "react";
import { Slot } from "@radix-ui/react-slot";
import { cva, type VariantProps } from "class-variance-authority";
import { cn } from "../../lib/utils";

// The app's one action button. Rows, cards and tabs use `Pressable` instead.
// See DESIGN.md → Buttons.
//
// - Every variant is borderless and flat: no border, shadow or gradient.
//   Filled variants are a solid fill; secondary and outline use the `--piece`
//   layer and step towards the foreground on hover.
// - Ghost-family variants (ghost, quiet, destructive-ghost) show a
//   `--list-row-hover` pill on hover and `--list-row-active` while on
//   (aria-pressed, aria-expanded, data-state=open, data-active).

/** The ghost hover pill on its own, for triggers that are not `Button` (menu triggers, composer pickers). */
export const GHOST_PILL_CLASS = [
	"hover:bg-(--list-row-hover) focus-visible:bg-(--list-row-hover)",
	"active:bg-(--list-row-active) aria-pressed:bg-(--list-row-active) aria-expanded:bg-(--list-row-active)",
	"data-[state=open]:bg-(--list-row-active) data-[active=true]:bg-(--list-row-active)",
	"aria-pressed:text-foreground aria-expanded:text-foreground data-[state=open]:text-foreground data-[active=true]:text-foreground",
].join(" ");

export const PIECE_FILL_CLASS =
	"bg-(--piece) text-foreground hover:bg-[color-mix(in_srgb,var(--piece)_80%,var(--foreground)_6%)] aria-expanded:bg-[color-mix(in_srgb,var(--piece)_80%,var(--foreground)_6%)] active:bg-[color-mix(in_srgb,var(--piece)_80%,var(--foreground)_6%)]";

// The default 16px icon size has zero specificity (`:where`) so a caller's
// `[&_svg]:size-*` always wins over it.
const buttonVariants = cva(
	"group/button inline-flex shrink-0 items-center justify-center gap-1.5 whitespace-nowrap rounded-(--radius-control) text-sm font-normal transition-[background-color,color,opacity,transform] duration-[120ms] ease-out outline-none select-none focus-visible:ring-2 focus-visible:ring-(--ring) active:scale-[0.98] motion-reduce:transition-none motion-reduce:active:scale-100 disabled:pointer-events-none disabled:opacity-50 [&_svg]:pointer-events-none [&_svg]:shrink-0 [:where(&_svg:not([class*='size-']))]:size-4",
	{
		variants: {
			variant: {
				/** The one main action in a region. Accent fill. */
				primary: "button-raised button-emphasis [--button-color:var(--primary)] text-primary-foreground",
				/** Brand-blue fill for a decision the turn is waiting on (approve, open link). */
				accent: "button-raised button-emphasis [--button-color:var(--color-brand-logo)] text-logo-accent-foreground",
				/** Quiet filled surface for secondary actions. */
				secondary: PIECE_FILL_CLASS,
				/** Contrast fallback only — prefer secondary. */
				outline: PIECE_FILL_CLASS,
				/** Transparent, foreground text, hover pill. */
				ghost: `text-foreground ${GHOST_PILL_CLASS}`,
				/** Ghost that rests muted and brightens on hover — toolbar and row actions. */
				quiet: `text-muted-foreground hover:text-foreground focus-visible:text-foreground ${GHOST_PILL_CLASS}`,
				/** Danger fill for irreversible actions. */
				destructive: "button-raised [--button-color:var(--color-danger-strong)] text-white",
				/** Quiet action with a red-tinted hover pill — remove, delete, kill. */
				"destructive-ghost": `text-muted-foreground hover:text-destructive focus-visible:text-destructive ${GHOST_PILL_CLASS} hover:bg-destructive/12 focus-visible:bg-destructive/12 active:bg-destructive/20 aria-pressed:bg-destructive/20 aria-expanded:bg-destructive/20 data-[state=open]:bg-destructive/20 data-[active=true]:bg-destructive/20`,
				/** Inline text action. Inherits color and font size; ignores size. */
				link: "h-auto rounded-sm p-0 text-[length:inherit] text-inherit underline underline-offset-2 hover:text-foreground",
			},
			size: {
				/** 28px */
				xs: "h-7 gap-1 px-2 text-xs",
				/** 32px */
				sm: "h-8 px-2.5 text-xs",
				/** 36px */
				default: "h-9 px-3",
				/** 40px */
				lg: "h-10 px-4",
				"icon-xs": "size-7",
				"icon-sm": "size-8",
				icon: "size-9",
				// Variants that own their own measurements.
				none: "",
			},
			shape: {
				default: "",
				/** Fully rounded — prompt chips and composer pills only. */
				pill: "rounded-full",
			},
			/** A long label takes several lines; the size becomes its smallest height. */
			wrap: {
				true: "max-w-full whitespace-normal break-words py-1",
				false: "",
			},
		},
		compoundVariants: [
			{ wrap: true, size: "xs", className: "h-auto min-h-7" },
			{ wrap: true, size: "sm", className: "h-auto min-h-8" },
			{ wrap: true, size: "default", className: "h-auto min-h-9" },
			{ wrap: true, size: "lg", className: "h-auto min-h-10" },
		],
		defaultVariants: {
			variant: "primary",
			size: "default",
			shape: "default",
		},
	},
);

export interface ButtonProps
	extends React.ButtonHTMLAttributes<HTMLButtonElement>, VariantProps<typeof buttonVariants> {
	asChild?: boolean;
}

export const Button = React.forwardRef<HTMLButtonElement, ButtonProps>(
	({ asChild = false, className, shape, size, variant, wrap, ...props }, ref) => {
		const Comp = asChild ? Slot : "button";
		const resolvedSize = variant === "link" ? "none" : size;
		return (
			<Comp
				className={cn(buttonVariants({ variant, size: resolvedSize, shape, wrap, className }))}
				ref={ref}
				{...props}
			/>
		);
	},
);

Button.displayName = "Button";

export { buttonVariants };
