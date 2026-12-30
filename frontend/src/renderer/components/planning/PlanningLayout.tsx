import type { ReactNode } from "react";

/** Frame of every planning screen. */
export function PlanningLayout({ children }: { projectId: string; children: ReactNode }) {
	return <div className="flex h-full min-h-0 flex-col overflow-y-auto">{children}</div>;
}
