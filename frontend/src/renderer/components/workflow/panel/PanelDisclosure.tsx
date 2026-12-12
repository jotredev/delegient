import { useId, useState, type ReactNode } from "react";
import { ChevronRight } from "@/components/app-icons";
import { cn } from "../../../lib/utils";
import { Pressable } from "../../ui/pressable";

/** A summary line that opens its content; the content is mounted only while open. */
export function PanelDisclosure({ summary, children, defaultOpen = false, className, triggerClassName }: { summary: ReactNode; children: ReactNode; defaultOpen?: boolean; className?: string; triggerClassName?: string }) {
	const [open, setOpen] = useState(defaultOpen);
	const id = useId();
	return (
		<div className={cn("mt-2.5 text-control", className)}>
			<Pressable
				aria-controls={id}
				aria-expanded={open}
				className={cn("flex w-full items-center gap-1.5 rounded-md py-1 font-medium text-muted-foreground focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring", triggerClassName)}
				onClick={() => setOpen((value) => !value)}
			>
				<ChevronRight aria-hidden="true" className={cn("size-3.5 shrink-0", open && "rotate-90")} />
				<span className="min-w-0">{summary}</span>
			</Pressable>
			{open ? (
				<div id={id} className="pt-1">
					{children}
				</div>
			) : null}
		</div>
	);
}
