import { motion, useReducedMotion } from "motion/react";
import { RadioGroup } from "radix-ui";
import { useId, type ReactNode } from "react";
import { cn } from "../../lib/utils";

export const SEGMENT_SPRING = { type: "spring", duration: 0.45, bounce: 0.15 } as const;
export const SEGMENT_INSTANT = { duration: 0 } as const;

export type SegmentedOption<T extends string> = {
	value: T;
	label: string;
	icon?: ReactNode;
	/** Trailing content such as a count. */
	badge?: ReactNode;
	disabled?: boolean;
	tabIndex?: number;
};

type SegmentedProps<T extends string> = {
	value: T;
	onValueChange: (value: T) => void;
	options: ReadonlyArray<SegmentedOption<T>>;
	"aria-label": string;
	className?: string;
};

export function Segmented<T extends string>({ value, onValueChange, options, className, "aria-label": ariaLabel }: SegmentedProps<T>) {
	const layoutId = useId();
	const reduced = useReducedMotion();
	return (
		<RadioGroup.Root
			value={value}
			onValueChange={(next) => onValueChange(next as T)}
			aria-label={ariaLabel}
			className={cn("inline-flex max-w-full items-center gap-1 rounded-[14px] bg-(--segmented) p-1", className)}
		>
			{options.map((option) => (
				<RadioGroup.Item
					key={option.value}
					value={option.value}
					disabled={option.disabled}
					tabIndex={option.tabIndex}
					className="relative inline-flex h-10 min-w-0 items-center justify-center gap-1.5 rounded-[10px] px-3 text-sm text-muted-foreground outline-none transition-colors duration-120 hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring active:scale-[0.98] disabled:pointer-events-none disabled:opacity-50 data-[state=checked]:text-foreground motion-reduce:transition-none"
				>
					{value === option.value ? (
						<motion.span
							layoutId={layoutId}
							transition={reduced ? SEGMENT_INSTANT : SEGMENT_SPRING}
							className="absolute inset-0 rounded-[10px] bg-(--segmented-active)"
						/>
					) : null}
					{option.icon ? <span className="relative shrink-0">{option.icon}</span> : null}
					<span className="relative min-w-0 truncate">{option.label}</span>
					{option.badge != null ? <span className="relative shrink-0 text-muted-foreground">{option.badge}</span> : null}
				</RadioGroup.Item>
			))}
		</RadioGroup.Root>
	);
}
