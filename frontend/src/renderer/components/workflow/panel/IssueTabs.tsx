import { useTranslation } from "react-i18next";
import { Segmented, SegmentedItem } from "../../ui/segmented";
import { isIssueTab, ISSUE_TABS, issueTabIcon, issueTabLabelKey, type IssueTab } from "./issue-tabs";

/** The issue panel's four views: icons with a tooltip, and the name of the chosen one. */
export function IssueTabs({ value, onValueChange }: { value: IssueTab; onValueChange: (tab: IssueTab) => void }) {
	const { t } = useTranslation();
	return (
		<Segmented
			aria-label={t("workflow.tab.listLabel.issue")}
			className="mt-2"
			display="reveal"
			onValueChange={(next) => {
				if (isIssueTab(next)) onValueChange(next);
			}}
			value={value}
		>
			{ISSUE_TABS.map((tab) => {
				const Icon = issueTabIcon[tab];
				return (
					<SegmentedItem key={tab} startIcon={<Icon aria-hidden="true" />} value={tab}>
						{t(issueTabLabelKey[tab])}
					</SegmentedItem>
				);
			})}
		</Segmented>
	);
}
