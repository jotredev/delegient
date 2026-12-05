import * as React from "react";
import { ToggleGroup as ToggleGroupPrimitive } from "radix-ui";
import { cn } from "../../../lib/utils";
import { SegmentedContext } from "./segmented-context";
import { useSegmentedMotion } from "./hooks/use-segmented-motion";
import type { SegmentedProps } from "./types";

/**
 * Segmented selector: a single choice among a few options, with a background that slides to the
 * chosen one. Built on the Radix toggle group for keyboard and semantics; `reveal` shows the name
 * only on the chosen option. Works controlled (`value`) or on its own (`defaultValue`).
 * Needs the app's `TooltipProvider` (mounted in `app/layout.tsx`).
 */
export function Segmented({
	value,
	defaultValue,
	onValueChange,
	display = "reveal",
	disabled,
	loop = true,
	className,
	children,
	ref,
	...props
}: SegmentedProps) {
	const [ownValue, setOwnValue] = React.useState(defaultValue ?? "");
	const current = value ?? ownValue;
	const rootRef = React.useRef<HTMLDivElement | null>(null);
	const indicatorRef = React.useRef<HTMLSpanElement | null>(null);

	useSegmentedMotion({ rootRef, indicatorRef, value: current, display });

	// Keeps the local ref for the motion hook and forwards the caller's ref.
	const setRef = React.useCallback(
		(node: HTMLDivElement | null) => {
			rootRef.current = node;
			if (typeof ref === "function") {
				ref(node);
			} else if (ref) {
				// eslint-disable-next-line no-param-reassign
				ref.current = node;
			}
		},
		[ref],
	);

	// Radix emits an empty value when the chosen option is pressed again; it is ignored.
	const handleValueChange = (next: string) => {
		if (!next) {
			return;
		}
		setOwnValue(next);
		onValueChange?.(next);
	};

	const context = React.useMemo(() => ({ display, value: current }), [display, current]);

	return (
		<ToggleGroupPrimitive.Root
			{...props}
			ref={setRef}
			type="single"
			orientation="horizontal"
			value={current}
			onValueChange={handleValueChange}
			disabled={disabled}
			loop={loop}
			data-slot="segmented"
			data-display={display}
			className={cn("relative flex w-full rounded-[14px] bg-(--segmented) p-1", className)}
		>
			<span
				ref={indicatorRef}
				aria-hidden="true"
				className="pointer-events-none absolute top-1 left-0 h-[calc(100%-8px)] rounded-[11px] bg-(--segmented-active)"
			/>
			<SegmentedContext.Provider value={context}>{children}</SegmentedContext.Provider>
		</ToggleGroupPrimitive.Root>
	);
}
