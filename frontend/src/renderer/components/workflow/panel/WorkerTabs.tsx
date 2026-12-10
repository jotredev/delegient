import { useTranslation } from "react-i18next";
import { Segmented, SegmentedItem } from "../../ui/segmented";
import { isWorkerTab, WORKER_TABS, workerTabIcon, workerTabLabelKey, type WorkerTab } from "./worker-tabs";

/** The worker panel's eight views: icons with a tooltip, and the name of the chosen one. */
export function WorkerTabs({ value, onValueChange }: { value: WorkerTab; onValueChange: (tab: WorkerTab) => void }) {
	const { t } = useTranslation();
	return (
		<Segmented
			aria-label={t("workflow.tab.listLabel.worker")}
			className="mt-2"
			display="reveal"
			onValueChange={(next) => {
				if (isWorkerTab(next)) onValueChange(next);
			}}
			value={value}
		>
			{WORKER_TABS.map((tab) => {
				const Icon = workerTabIcon[tab];
				return (
					<SegmentedItem key={tab} startIcon={<Icon aria-hidden="true" />} value={tab}>
						{t(workerTabLabelKey[tab])}
					</SegmentedItem>
				);
			})}
		</Segmented>
	);
}
