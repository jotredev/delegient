import type { HTMLAttributes, ReactNode } from "react";
import { cn } from "../../../lib/utils";

/** One block of a panel: a `--sb-card` surface on the lane, a muted title and the content (the mockup's `.sec`). */
export function PanelSection({ title, children, className, tone, ...rest }: Omit<HTMLAttributes<HTMLElement>, "title"> & { title?: ReactNode; tone?: "good" | "bad" }) {
	return (
		<section
			className={cn(
				"mt-2.5 rounded-[14px] bg-(--sb-card) px-3.5 py-3 text-sm",
				tone === "good" && "bg-[color-mix(in_srgb,var(--sb-green)_9%,var(--sb-card))]",
				tone === "bad" && "bg-[color-mix(in_srgb,var(--sb-coral)_9%,var(--sb-card))]",
				className,
			)}
			data-panel-section=""
			{...rest}
		>
			{title ? <h3 className="mb-2 text-control font-medium text-muted-foreground">{title}</h3> : null}
			{children}
		</section>
	);
}
