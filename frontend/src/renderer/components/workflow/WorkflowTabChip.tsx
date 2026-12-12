import { useTranslation } from "react-i18next";
import { Workflow } from "@/components/app-icons";
import { TerminalTabFrame } from "../TerminalTabFrame";

/** The Workflow tab in an orchestrator's tab strip. It is never closable. */
export function WorkflowTabChip({ active, issueNumber, onActivate }: {
	active: boolean;
	issueNumber: number;
	onActivate: () => void;
}) {
	const { t } = useTranslation();
	const label = t("workflow.tab");
	return (
		<TerminalTabFrame
			active={active}
			buttonProps={{
				"aria-label": t("workflow.tab.aria", { number: issueNumber }),
				"aria-selected": active,
				onClick: onActivate,
				role: "tab",
				tabIndex: active ? 0 : -1,
				title: label,
				type: "button",
			}}
			icon={<Workflow aria-hidden="true" className="size-icon-base shrink-0" />}
			label={label}
		/>
	);
}
