"use client";

import * as React from "react";
import { Switch as SwitchPrimitive } from "radix-ui";

import { cn } from "@/lib/utils";

/**
 * One switch for the whole app. Size is deliberately not a prop: the control
 * reads as the same affordance in a settings row and in a dense menu row, so a
 * per-call-site size only lets those surfaces drift apart.
 *
 * The thumb sits 1px inside the track (padding) on every side. Borderless:
 * the track is a foreground tint, solid when checked.
 */
function Switch({ className, ...props }: React.ComponentProps<typeof SwitchPrimitive.Root>) {
	return (
		<SwitchPrimitive.Root
			data-slot="switch"
			className={cn(
				"peer relative inline-flex h-4 w-8 shrink-0 cursor-pointer items-center rounded-full border-0 bg-foreground/15 p-px transition-[background-color] duration-fast ease-out outline-none after:absolute after:-inset-x-3 after:-inset-y-2 focus-visible:ring-2 focus-visible:ring-ring/45 data-[state=checked]:bg-foreground motion-reduce:transition-none disabled:cursor-not-allowed disabled:opacity-50",
				className,
			)}
			{...props}
		>
			<SwitchPrimitive.Thumb
				data-slot="switch-thumb"
				className="pointer-events-none block size-3.5 rounded-full bg-background transition-transform duration-fast ease-out motion-reduce:transition-none data-[state=unchecked]:translate-x-0 data-[state=checked]:translate-x-4"
			/>
		</SwitchPrimitive.Root>
	);
}

export { Switch };
