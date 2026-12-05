"use client";

import * as React from "react";
import { Check } from "@/components/app-icons";
import { Checkbox as CheckboxPrimitive } from "radix-ui";

import { cn } from "../../lib/utils";

const Checkbox = React.forwardRef<
	React.ElementRef<typeof CheckboxPrimitive.Root>,
	React.ComponentPropsWithoutRef<typeof CheckboxPrimitive.Root>
>(({ className, ...props }, ref) => (
	<CheckboxPrimitive.Root
		ref={ref}
		className={cn(
			"grid size-[18px] shrink-0 place-items-center rounded-[6px] border-0 bg-foreground/10 text-background outline-none transition-[background-color,transform] duration-fast hover:bg-foreground/20 focus-visible:ring-2 focus-visible:ring-ring/45 active:scale-[0.98] disabled:cursor-not-allowed disabled:opacity-50 data-[state=checked]:bg-foreground data-[state=checked]:hover:bg-foreground motion-reduce:transition-none",
			className,
		)}
		{...props}
	>
		<CheckboxPrimitive.Indicator>
			<Check className="size-3 stroke-[2.5]" aria-hidden="true" />
		</CheckboxPrimitive.Indicator>
	</CheckboxPrimitive.Root>
));

Checkbox.displayName = "Checkbox";

export { Checkbox };
