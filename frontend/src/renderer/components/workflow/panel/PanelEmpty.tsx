import type { ReactNode } from "react";
import { cn } from "../../../lib/utils";

/** An honest empty state: says what is missing and, when it helps, where to look instead. Never invents content. */
export function PanelEmpty({ children, action, className }: { children: ReactNode; action?: ReactNode; className?: string }) {
	return (
		<div className="flex flex-col items-start gap-1.5" data-panel-empty="">
			<p className={cn("text-control text-muted-foreground", className)}>{children}</p>
			{action}
		</div>
	);
}
