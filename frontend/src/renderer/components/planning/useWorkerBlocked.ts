import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { apiErrorCode } from "../../lib/api-client";
import { issuePreviewQueryOptions } from "./IdeaLaunch";
import type { PlanningIdea } from "./usePlanning";

/**
 * Why a plan cannot go to a worker, if it cannot: a worker needs an issue. A
 * menu calls `read` before opening, so that it opens on its final contents.
 */
export function useWorkerBlocked(idea: PlanningIdea) {
	const { t } = useTranslation();
	const client = useQueryClient();
	const preview = useQuery({ ...issuePreviewQueryOptions(idea), enabled: false });
	const blocked =
		!idea.issue && apiErrorCode(preview.error) === "PLANNING_NO_TRACKER" ? t("planning.launch.noTracker") : undefined;
	// A failure is kept in the query; any other than this one shows on choosing.
	const read = () => (idea.issue ? Promise.resolve() : client.prefetchQuery(issuePreviewQueryOptions(idea)));
	return { blocked, read };
}
