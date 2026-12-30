import { useTranslation } from "react-i18next";
import { Button } from "../ui/button";
import type { PlanningIdea } from "./usePlanning";

/** Creating issues and launching arrive later; the buttons hold their place. */
export function IdeaLaunchActions({ layout }: { ideas: PlanningIdea[]; layout: "card" | "panel" }) {
	const { t } = useTranslation();
	return (
		<div className={layout === "card" ? "flex flex-wrap gap-2" : "flex flex-col gap-2"} data-layout={layout}>
			<Button type="button" variant="outline" disabled>
				{t("planning.launch.createIssues")}
			</Button>
			<Button type="button" disabled>
				{t("planning.launch.start")}
			</Button>
		</div>
	);
}
