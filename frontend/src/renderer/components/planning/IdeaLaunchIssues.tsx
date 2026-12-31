import { useState } from "react";
import { useTranslation } from "react-i18next";
import { ConfirmDialog } from "../ConfirmDialog";
import { Button } from "../ui/button";
import { useLaunchErrorText, usePlanningIssues, type IssuesOutcome } from "./IdeaLaunch";
import type { PlanningIdea } from "./usePlanning";

/** "Create issue": shows the repository and titles first, then each outcome. */
export function IdeaLaunchIssues({
	projectId,
	ideas,
	className,
}: {
	projectId: string;
	ideas: PlanningIdea[];
	className?: string;
}) {
	const { t } = useTranslation();
	const errorText = useLaunchErrorText();
	const issues = usePlanningIssues(projectId);
	const [outcome, setOutcome] = useState<{ created: boolean; data: IssuesOutcome }>();
	const label = ideas.length > 1 ? t("planning.launch.createIssuesMany") : t("planning.launch.createIssues");

	const ask = (preview: boolean) => {
		if (issues.isPending) return;
		issues.mutate(
			{
				ideaIds: ideas.map((idea) => idea.id),
				preview,
				// Confirming covers only what the dialog shows.
				fingerprints: preview
					? undefined
					: Object.fromEntries(outcome?.data.results.flatMap((r) => (r.fingerprint ? [[r.ideaId, r.fingerprint]] : [])) ?? []),
			},
			{
				onSuccess: (data) => {
					const created = !preview && !data.changed;
					setOutcome(created && data.results.every((result) => result.issue) ? undefined : { created, data });
				},
			},
		);
	};

	return (
		<>
			<Button type="button" variant="outline" size="sm" className={className} disabled={issues.isPending} onClick={() => ask(true)}>
				{label}
			</Button>
			{issues.error && !outcome ? (
				<p role="alert" className="basis-full text-caption text-error">
					{errorText(issues.error)}
				</p>
			) : null}
			<ConfirmDialog
				open={Boolean(outcome)}
				title={label}
				description={t("planning.launch.publishTo", { repo: outcome?.data.repo ?? "" })}
				confirmLabel={outcome?.created ? t("planning.launch.retry") : t("planning.launch.create")}
				busy={issues.isPending}
				busyLabel={t("planning.launch.creating")}
				error={issues.error ? errorText(issues.error) : null}
				onConfirm={() => ask(false)}
				onOpenChange={(next) => {
					if (next) return;
					setOutcome(undefined);
					issues.reset();
				}}
			>
				{outcome?.data.changed ? (
					<p role="alert" className="text-caption text-error">
						{t("planning.launch.changed")}
					</p>
				) : null}
				<ul className="flex max-h-60 flex-col gap-2 overflow-y-auto text-control">
					{outcome?.data.results.map((result) => (
						<li key={result.ideaId} className="break-words">
							{result.title}
							{result.issue ? (
								<span className="block text-caption text-muted-foreground">
									{t(outcome.created ? "planning.launch.created" : "planning.launch.already", { number: result.issue.number })}
								</span>
							) : result.errorCode ? (
								<span className="block text-caption text-error">
									{result.errorCode === "PLANNING_ISSUE_REJECTED"
										? t("planning.launch.rejected", { reason: result.error })
										: t("planning.launch.unconfirmed")}
								</span>
							) : null}
						</li>
					))}
				</ul>
			</ConfirmDialog>
		</>
	);
}
