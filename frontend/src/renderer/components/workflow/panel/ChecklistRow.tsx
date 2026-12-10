import { useTranslation } from "react-i18next";
import { Check, CircleX, Hourglass } from "@/components/app-icons";
import type { ReactNode } from "react";

export type ChecklistState = "ok" | "no" | "wait";

const iconClass = "mt-0.5 size-3.5 shrink-0";

/** A condition with its state as an icon AND a word for assistive tech: colour is never the only signal. */
export function ChecklistRow({ state, children, detail }: { state: ChecklistState; children: ReactNode; detail?: ReactNode }) {
	const { t } = useTranslation();
	return (
		<li className="flex items-start gap-2" data-state={state}>
			{state === "ok" ? (
				<Check aria-hidden="true" className={`${iconClass} text-(--sb-green)`} />
			) : state === "no" ? (
				<CircleX aria-hidden="true" className={`${iconClass} text-(--sb-coral)`} />
			) : (
				<Hourglass aria-hidden="true" className={`${iconClass} text-muted-foreground`} />
			)}
			<span className="min-w-0">
				<span className="sr-only">{t(state === "ok" ? "workflow.gate.state.ok" : state === "no" ? "workflow.gate.state.no" : "workflow.gate.state.wait")}: </span>
				{children}
				{detail ? <span className="text-muted-foreground"> · {detail}</span> : null}
			</span>
		</li>
	);
}
