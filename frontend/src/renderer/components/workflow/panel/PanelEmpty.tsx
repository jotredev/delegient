import type { ReactNode } from "react";

/** An honest empty state: says what is missing and, when it helps, where to look instead. Never invents content. */
export function PanelEmpty({ children, action }: { children: ReactNode; action?: ReactNode }) {
	return (
		<div className="flex flex-col items-start gap-1.5" data-panel-empty="">
			<p className="text-control text-muted-foreground">{children}</p>
			{action}
		</div>
	);
}
