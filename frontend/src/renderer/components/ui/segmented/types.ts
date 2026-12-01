import type * as React from "react";

// How the options look: `reveal` names only the chosen one, `full` names every one.
export type SegmentedDisplay = "reveal" | "full";

// An accessible name is mandatory: either `aria-label` or `aria-labelledby` (or both).
export type SegmentedLabelProps = { "aria-label": string; "aria-labelledby"?: string } | { "aria-labelledby": string; "aria-label"?: string };

// Props of the selector's own behaviour; the native `div` props are merged below.
interface SegmentedOwnProps {
	/** Value of the chosen option when the parent controls it; a value that matches no option leaves none chosen and hides the background. */
	value?: string;
	/** Value of the option chosen at first when the component keeps its own state. */
	defaultValue?: string;
	/** Called with the new value; never with an empty one, so an option always stays chosen. */
	onValueChange?: (value: string) => void;
	/** `reveal` (default) shows the name only on the chosen option; `full` shows every name. */
	display?: SegmentedDisplay;
	/** Disables every option. */
	disabled?: boolean;
	/** Whether the arrow keys wrap from the last option to the first (default true). */
	loop?: boolean;
}

// Props of `Segmented`: native `div` props, its own props and a required accessible name.
export type SegmentedProps = Omit<React.ComponentProps<"div">, "defaultValue" | "dir" | "aria-label" | "aria-labelledby"> &
	SegmentedOwnProps &
	SegmentedLabelProps;

// Props of `SegmentedItem`: native `button` props plus its own.
export interface SegmentedItemProps extends Omit<React.ComponentProps<"button">, "value" | "type" | "children"> {
	/** Unique value of the option, reported by `onValueChange`. */
	value: string;
	/** Icon shown before the name. */
	startIcon?: React.ReactNode;
	/** Name of the option (or anything that names it). */
	children: React.ReactNode;
	/** Content of the label shown on hover when only the icon is visible; `false` turns it off. Defaults to `children`. */
	tooltip?: React.ReactNode | false;
}

// What the options read from their selector: the display mode and the chosen value.
export interface SegmentedContextValue {
	display: SegmentedDisplay;
	value: string;
}
