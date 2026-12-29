import { agentLabel } from "@aoagents/product-ui";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { ChevronDown } from "lucide-react";
import { useTranslation } from "react-i18next";
import { useAgentReadinessQuery, useEnsureAgentReadiness } from "../../../hooks/useAgentReadinessQuery";
import { workspaceQueryKeyForHost } from "../../../hooks/useWorkspaceQuery";
import { buildRankedAgentOptions, isLaunchableAgent, isReadyAgent } from "../../../lib/agent-select-options";
import { apiErrorException } from "../../../lib/api-error-exception";
import { clientForSessionHost } from "../../../lib/host-clients";
import { useNavigateToSession } from "../../../lib/navigate-to-session";
import { KNOWN_REVIEWER_HARNESS_IDS, type ReviewerHarnessId } from "../../../lib/reviewer-harnesses";
import { sessionReviewsQueryKey } from "../../../lib/session-reviews";
import { workflowPlanQueryRoot } from "../../../lib/workflow-plan";
import { requestReviewerTab } from "../../../stores/reviewer-tab-request";
import { ProviderMark } from "../../chat/ProviderMark";
import { REVIEWER_AGENT_PRIORITY_RANK } from "../../ReviewerSelect";
import { Button } from "../../ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "../../ui/dropdown-menu";

/** What a person can do about a failed review: run it again, hand it to another reviewer, or read its conversation. */
export function ReviewerFailureActions({ workerSessionId, hostId, projectId, currentHarness, prUrl }: {
	workerSessionId: string;
	hostId?: string;
	projectId: string;
	currentHarness: string;
	/** The one PR to review again; without it the pass covers every eligible PR of the session. */
	prUrl?: string;
}) {
	const { t } = useTranslation();
	const queryClient = useQueryClient();
	const navigateToSession = useNavigateToSession();
	const reviewsKey = sessionReviewsQueryKey(workerSessionId, hostId);
	const path = { sessionId: workerSessionId };

	// The same reviewer agents the inspector's picker offers, limited to the ones that can run.
	useEnsureAgentReadiness({ hostId });
	const agents = useAgentReadinessQuery(true, hostId).data?.agents ?? [];
	const selectable = hostId ? isLaunchableAgent : isReadyAgent;
	const others = buildRankedAgentOptions({
		agents: agents.filter((agent) => KNOWN_REVIEWER_HARNESS_IDS.has(agent.id) && agent.id !== currentHarness && selectable(agent)),
		priorityRank: REVIEWER_AGENT_PRIORITY_RANK,
		fallbackAgents: [],
	}).sort((a, b) => a.priorityRank - b.priorityRank || a.label.localeCompare(b.label));

	// Retry names the reviewer that failed; after a switch the worker's new reviewer is already selected.
	const trigger = async (harness?: ReviewerHarnessId) => {
		const { error } = await clientForSessionHost(hostId).POST("/api/v1/sessions/{sessionId}/reviews/trigger", {
			params: { path },
			body: { ...(harness ? { harness } : {}), ...(prUrl ? { prUrl } : {}), rerun: true },
		});
		if (error) throw apiErrorException(error, t("inspector.unableStartReview"));
	};
	const refresh = () => {
		void queryClient.invalidateQueries({ queryKey: workflowPlanQueryRoot });
		void queryClient.invalidateQueries({ queryKey: reviewsKey });
	};
	const retry = useMutation({ mutationFn: () => trigger(KNOWN_REVIEWER_HARNESS_IDS.has(currentHarness) ? (currentHarness as ReviewerHarnessId) : undefined), onSettled: refresh });
	const switchReviewer = useMutation({
		// The worker's view holds its reviewer tab while a switch is in flight.
		mutationKey: [...reviewsKey, "switch-reviewer"],
		mutationFn: async (harness: ReviewerHarnessId) => {
			const { error } = await clientForSessionHost(hostId).POST("/api/v1/sessions/{sessionId}/reviews/switch", {
				params: { path },
				body: { harness },
			});
			if (error) throw apiErrorException(error, t("inspector.unableStartReview"));
			await trigger();
		},
		onSettled: () => {
			refresh();
			void queryClient.invalidateQueries({ queryKey: workspaceQueryKeyForHost(hostId) });
		},
	});
	const pending = retry.isPending || switchReviewer.isPending;
	const error = retry.error ?? switchReviewer.error;

	return (
		<div className="flex flex-col gap-2">
			<div className="flex flex-wrap items-center gap-2">
				<Button disabled={pending} onClick={() => { switchReviewer.reset(); retry.mutate(); }} size="sm" type="button">
					{t("workflow.reviewer.actions.retry")}
				</Button>
				<DropdownMenu>
					<DropdownMenuTrigger asChild>
						<Button disabled={pending || others.length === 0} size="sm" type="button" variant="secondary">
							{t("workflow.reviewer.actions.switch")}
							<ChevronDown aria-hidden="true" className="size-icon-sm" />
						</Button>
					</DropdownMenuTrigger>
					<DropdownMenuContent align="start" className="min-w-52">
						{others.map((agent) => (
							<DropdownMenuItem key={agent.id} onSelect={() => { retry.reset(); switchReviewer.mutate(agent.id as ReviewerHarnessId); }}>
								<ProviderMark className="size-icon-sm" provider={agent.id} />
								{agent.label || agentLabel(agent.id)}
							</DropdownMenuItem>
						))}
					</DropdownMenuContent>
				</DropdownMenu>
				<Button
					onClick={() => {
						requestReviewerTab(workerSessionId);
						navigateToSession(projectId, workerSessionId, hostId);
					}}
					size="sm"
					type="button"
					variant="secondary"
				>
					{t("workflow.reviewer.actions.open")}
				</Button>
			</div>
			{error ? (
				<p className="text-control text-destructive [overflow-wrap:anywhere]" role="alert">
					{t("workflow.reviewer.actions.failed", { error: error.message })}
				</p>
			) : null}
		</div>
	);
}
