import { useTranslation } from "react-i18next";
import { LayoutDashboard } from "@/components/app-icons";
import { TerminalTabFrame } from "./TerminalTabFrame";
import { WORKFLOW_TAB_KEY } from "./workflow/WorkflowTab";

export const BOARD_TAB_KEY = "board";

/** The tabs that lead an orchestrator's strip and cover its centre area. */
export type OverviewTab = typeof WORKFLOW_TAB_KEY | typeof BOARD_TAB_KEY;

export function isOverviewTab(key: string): key is OverviewTab {
	return key === WORKFLOW_TAB_KEY || key === BOARD_TAB_KEY;
}

/** An orchestrator's Board tab in the workspace strip. It is always there, so it has no close button. */
export function BoardTabChip({ active, onActivate }: { active: boolean; onActivate: () => void }) {
	const { t } = useTranslation();
	const label = t("shell.board");
	return (
		<TerminalTabFrame
			active={active}
			buttonProps={{
				"aria-label": label,
				"aria-selected": active,
				onClick: onActivate,
				role: "tab",
				tabIndex: active ? 0 : -1,
				title: label,
				type: "button",
			}}
			icon={<LayoutDashboard aria-hidden="true" className="size-icon-base shrink-0" />}
			label={label}
		/>
	);
}
