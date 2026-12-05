import * as TabsPrimitive from "@radix-ui/react-tabs";
import { SEGMENTED_MOTION } from "./segmented/constants";
import { motion, useReducedMotion } from "motion/react";
import { createContext, useCallback, useContext, useId, useState } from "react";
import { cn } from "../../lib/utils";

// The same slide as Segmented (RapidAuth's 0.45s power3.out), so tabs and segmented
// selectors move identically.
const SEGMENT_SPRING = SEGMENTED_MOTION.indicator;
const SEGMENT_INSTANT = { duration: 0 } as const;

type TabsContextValue = { active: string | undefined; layoutId: string };
const TabsContext = createContext<TabsContextValue>({ active: undefined, layoutId: "" });

export function Tabs({ value, defaultValue, onValueChange, ...props }: React.ComponentPropsWithoutRef<typeof TabsPrimitive.Root>) {
	const layoutId = useId();
	const [inner, setInner] = useState(defaultValue);
	const active = value ?? inner;
	const handleChange = useCallback(
		(next: string) => {
			setInner(next);
			onValueChange?.(next);
		},
		[onValueChange],
	);
	return (
		<TabsContext.Provider value={{ active, layoutId }}>
			<TabsPrimitive.Root value={value} defaultValue={defaultValue} onValueChange={handleChange} {...props} />
		</TabsContext.Provider>
	);
}

export function TabsList({ className, ...props }: React.ComponentPropsWithoutRef<typeof TabsPrimitive.List>) {
	return (
		<TabsPrimitive.List
			className={cn("inline-flex w-fit max-w-full items-center justify-center gap-1 rounded-[14px] bg-(--segmented) p-1 text-muted-foreground", className)}
			{...props}
		/>
	);
}

export function TabsTrigger({
	className,
	children,
	value,
	indicator = true,
	...props
}: React.ComponentPropsWithoutRef<typeof TabsPrimitive.Trigger> & { indicator?: boolean }) {
	const { active, layoutId } = useContext(TabsContext);
	const reduced = useReducedMotion();
	return (
		<TabsPrimitive.Trigger
			value={value}
			className={cn(
				"relative inline-flex h-10 min-w-0 flex-auto items-center justify-center gap-2 rounded-[10px] px-3 text-sm font-medium text-muted-foreground outline-none transition-colors duration-120 hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring active:scale-[0.98] disabled:pointer-events-none disabled:opacity-50 data-[state=active]:text-foreground motion-reduce:transition-none",
				className,
			)}
			{...props}
		>
			{indicator && active === value ? (
				<motion.span
					layoutId={layoutId}
					transition={reduced ? SEGMENT_INSTANT : SEGMENT_SPRING}
					className="absolute inset-0 rounded-[10px] bg-(--segmented-active)"
				/>
			) : null}
			<span className="relative min-w-0 truncate">{children}</span>
		</TabsPrimitive.Trigger>
	);
}

export function TabsContent({ className, ...props }: React.ComponentPropsWithoutRef<typeof TabsPrimitive.Content>) {
	return <TabsPrimitive.Content className={cn("flex-1 text-sm outline-none", className)} {...props} />;
}
