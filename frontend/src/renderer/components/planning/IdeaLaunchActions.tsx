import { useNavigate } from "@tanstack/react-router";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { ConfirmDialog } from "../ConfirmDialog";
import { Button } from "../ui/button";
import { hasDifferentIssues, runningSession, useIssueCheck, useLaunchErrorText, useLaunchIdeas } from "./IdeaLaunch";
import { IdeaLaunchIssues } from "./IdeaLaunchIssues";
import type { PlanningIdea } from "./usePlanning";

/** Takes one or several ideas to an orchestrator or to the tracker. */
export function IdeaLaunchActions({ ideas, layout }: { ideas: PlanningIdea[]; layout: "card" | "panel" }) {
	const { t } = useTranslation();
	const navigate = useNavigate();
	const errorText = useLaunchErrorText();
	const projectId = ideas[0]?.projectId ?? "";
	const launch = useLaunchIdeas(projectId);
	const [asking, setAsking] = useState(false);
	useIssueCheck(projectId, ideas.some((idea) => idea.issue && !idea.issue.closedAt));
	if (!ideas.length) return null;

	const sessions = ideas.map(runningSession);
	const running = ideas.filter((idea) => runningSession(idea));
	const shared = sessions.every((session) => session && session === sessions[0]) ? sessions[0] : undefined;
	const different = hasDifferentIssues(ideas);
	const pending = ideas.flatMap((idea) =>
		idea.questions.filter((question) => !question.answeredAt).map((question) => ({ ...question, idea: idea.title })),
	);
	const blocked = running.length
		? t("planning.launch.someRunning", { titles: running.map((idea) => idea.title).join(", ") })
		: different
			? t("planning.launch.differentIssues")
			: undefined;

	const open = (sessionId: string) => void navigate({ to: "/projects/$projectId/sessions/$sessionId", params: { projectId, sessionId } });
	const start = () => {
		if (launch.isPending) return;
		launch.mutate(
			ideas.map((idea) => idea.id),
			{
				onSuccess: (sessionId) => {
					setAsking(false);
					open(sessionId);
				},
			},
		);
	};
	const size = layout === "card" ? "sm" : "default";
	// In a card the two buttons share a row, and stack if a language needs it.
	const share = layout === "card" ? "flex-1" : undefined;

	return (
		<div className="flex min-w-0 flex-col gap-2" data-layout={layout}>
			<div className={layout === "card" ? "flex flex-wrap gap-2" : "flex flex-col gap-2"}>
				{shared ? (
					<Button type="button" size={size} onClick={() => open(shared)}>
						{t("planning.launch.view")}
					</Button>
				) : (
					<>
						{!running.length && ideas.some((idea) => !idea.issue) ? (
							<IdeaLaunchIssues projectId={projectId} ideas={ideas} size={size} className={share} />
						) : null}
						<Button
							type="button"
							size={size}
							className={share}
							disabled={Boolean(blocked) || launch.isPending}
							onClick={() => (pending.length ? setAsking(true) : start())}
						>
							{launch.isPending ? t("planning.launch.opening") : t(layout === "card" ? "planning.launch.startShort" : "planning.launch.start")}
						</Button>
					</>
				)}
			</div>
			{!shared && blocked ? <p className="text-caption text-muted-foreground">{blocked}</p> : null}
			{launch.error && !asking ? (
				<p role="alert" className="text-caption text-error">
					{errorText(launch.error)}
				</p>
			) : null}
			<ConfirmDialog
				open={asking}
				title={t("planning.launch.pendingTitle")}
				description={t("planning.launch.pendingBody")}
				confirmLabel={t("planning.launch.openAnyway")}
				busy={launch.isPending}
				busyLabel={t("planning.launch.opening")}
				error={launch.error ? errorText(launch.error) : null}
				onConfirm={start}
				onOpenChange={setAsking}
			>
				<ul className="flex max-h-60 flex-col gap-1 overflow-y-auto text-control">
					{pending.map((question) => (
						<li key={question.id} className="break-words">
							{ideas.length > 1 ? <span className="text-muted-foreground">{question.idea}: </span> : null}
							{question.text}
						</li>
					))}
				</ul>
			</ConfirmDialog>
		</div>
	);
}
