import { useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { apiErrorCode } from "../../lib/api-client";
import { ConfirmDialog } from "../ConfirmDialog";
import {
	issuePreviewQueryOptions,
	useLaunchErrorText,
	useLaunchPlan,
	usePlanningIssues,
	type IssuesOutcome,
	type LaunchTarget,
} from "./IdeaLaunch";
import type { PlanningIdea } from "./usePlanning";

type Step =
	// `target` is what to launch once the plan has its issue; without it the issue is all that was asked.
	| { kind: "issue"; data: IssuesOutcome; target?: LaunchTarget; attempted?: boolean }
	| { kind: "pending"; target: LaunchTarget };

/**
 * Creating a plan's issue and launching it, with their confirmations. The
 * caller places `dialog` outside any menu. `onError` takes the failures that
 * have no dialog to show them; without it they are in `error`.
 */
export function usePlanLaunch(idea: PlanningIdea, onError?: (message: string) => void) {
	const { t } = useTranslation();
	const navigate = useNavigate();
	const client = useQueryClient();
	const errorText = useLaunchErrorText();
	const launch = useLaunchPlan(idea.projectId);
	const issues = usePlanningIssues(idea.projectId);
	const [step, setStep] = useState<Step>();
	const [preparing, setPreparing] = useState(false);
	const [failure, setFailure] = useState<unknown>();
	const busy = preparing || launch.isPending || issues.isPending;
	const pending = idea.questions.filter((question) => !question.answeredAt);

	const report = (error: unknown, inDialog: boolean) => {
		setFailure(error);
		if (!inDialog) onError?.(errorText(error));
	};
	const run = (target: LaunchTarget, inDialog: boolean) =>
		launch.mutate(
			{ ideaId: idea.id, target },
			{
				onSuccess: ({ sessionId, queued }) => {
					setStep(undefined);
					// A queued worker has no session to open yet.
					if (queued || !sessionId) return;
					void navigate({ to: "/projects/$projectId/sessions/$sessionId", params: { projectId: idea.projectId, sessionId } });
				},
				onError: (error) => report(error, inDialog),
			},
		);
	const proceed = (target: LaunchTarget) => (pending.length ? setStep({ kind: "pending", target }) : run(target, false));

	const prepare = async (target?: LaunchTarget) => {
		if (busy) return;
		setFailure(undefined);
		if (target && idea.issue) return proceed(target);
		setPreparing(true);
		try {
			const data = await client.fetchQuery({ ...issuePreviewQueryOptions(idea), staleTime: 0 });
			if (target && data.results[0]?.issue) proceed(target);
			else setStep({ kind: "issue", data, target });
		} catch (error) {
			// An orchestrator can be launched where there is nowhere to open an issue.
			if (target === "orchestrator" && apiErrorCode(error) === "PLANNING_NO_TRACKER") proceed(target);
			else report(error, false);
		} finally {
			setPreparing(false);
		}
	};

	const confirm = () => {
		if (busy || !step) return;
		setFailure(undefined);
		if (step.kind === "pending") return run(step.target, true);
		const { data, target } = step;
		// The issue is there already when launching it is what failed.
		if (target && data.results[0]?.issue) return run(target, true);
		issues.mutate(
			{
				ideaIds: [idea.id],
				preview: false,
				// Confirming covers only what the dialog shows.
				fingerprints: Object.fromEntries(data.results.flatMap((r) => (r.fingerprint ? [[r.ideaId, r.fingerprint]] : []))),
			},
			{
				onSuccess: (next) => {
					if (next.changed) return setStep({ kind: "issue", data: next, target });
					if (!next.results[0]?.issue) return setStep({ kind: "issue", data: next, target, attempted: true });
					if (!target) return setStep(undefined);
					setStep({ kind: "issue", data: next, target });
					run(target, true);
				},
				onError: (error) => report(error, true),
			},
		);
	};

	const close = () => {
		setStep(undefined);
		setFailure(undefined);
	};
	const result = step?.kind === "issue" ? step.data.results[0] : undefined;
	const title =
		step?.kind === "pending"
			? t("planning.launch.pendingTitle")
			: step?.target
				? t("planning.launch.createAndLaunchTitle")
				: t("planning.launch.createIssues");
	const confirmLabel =
		step?.kind === "pending"
			? t("planning.launch.openAnyway")
			: step?.attempted
				? t("planning.launch.retry")
				: step?.target
					? t("planning.launch.createAndLaunch")
					: t("planning.launch.create");
	const questions = (
		<ul className="flex max-h-60 flex-col gap-1 overflow-y-auto text-control">
			{pending.map((question) => (
				<li key={question.id} className="break-words">
					{question.text}
				</li>
			))}
		</ul>
	);

	const dialog = (
		<ConfirmDialog
			open={Boolean(step)}
			title={title}
			description={
				step?.kind === "issue" ? t("planning.launch.publishTo", { repo: step.data.repo }) : t("planning.launch.pendingBody")
			}
			confirmLabel={confirmLabel}
			busy={launch.isPending || issues.isPending}
			busyLabel={launch.isPending ? t("planning.launch.opening") : t("planning.launch.creating")}
			error={step && failure ? errorText(failure) : null}
			onConfirm={confirm}
			onOpenChange={(open) => {
				if (!open) close();
			}}
		>
			{step?.kind === "pending" ? (
				questions
			) : step ? (
				<div className="flex flex-col gap-3 text-control">
					{step.data.changed ? (
						<p role="alert" className="text-caption text-error">
							{t("planning.launch.changed")}
						</p>
					) : null}
					<p className="break-words">
						{result?.title}
						{result?.issue ? (
							<span className="block text-caption text-muted-foreground">
								{t("planning.launch.already", { number: result.issue.number })}
							</span>
						) : result?.errorCode ? (
							<span className="block text-caption text-error">
								{result.errorCode === "PLANNING_ISSUE_REJECTED"
									? t("planning.launch.rejected", { reason: result.error })
									: t("planning.launch.unconfirmed")}
							</span>
						) : null}
					</p>
					{step.target ? (
						<p className="text-muted-foreground">
							{t(step.target === "worker" ? "planning.launch.thenWorker" : "planning.launch.thenOrchestrator")}
						</p>
					) : null}
					{step.target && pending.length ? (
						<div className="flex flex-col gap-1">
							<p className="text-muted-foreground">{t("planning.launch.stillOpen")}</p>
							{questions}
						</div>
					) : null}
				</div>
			) : null}
		</ConfirmDialog>
	);

	return {
		createIssue: () => void prepare(),
		start: (target: LaunchTarget) => void prepare(target),
		busy,
		opening: launch.isPending,
		error: !step && failure ? errorText(failure) : undefined,
		dialog,
	};
}
