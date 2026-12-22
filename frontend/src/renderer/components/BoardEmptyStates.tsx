import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { motion, useReducedMotion } from "motion/react";
import { LayoutGrid } from "./app-icons";
import type { ProjectOrchestratorAction } from "../hooks/useProjectOrchestratorAction";
import { getAgentActivityView } from "../lib/session-presentation";
import { useOnboardingStep } from "../lib/onboarding-telemetry";
import { useShell } from "../lib/shell-context";
import { useOrchestratorReplyState } from "../stores/orchestrator-reply-store";
import { useUiStore } from "../stores/ui-store";
import { STANDALONE_WORKSPACE_ID } from "../types/workspace";
import { CreateProjectFlow } from "./CreateProjectFlow";
import { orchestratorReplyLabel } from "./OrchestratorReplyIcon";
import { ProjectSourceCard } from "./ProjectSourceCard";
import { TopbarActionError } from "./TopbarActionError";
import { Button } from "./ui/button";
import { WelcomePanel } from "./WelcomePanel";

// Board empty states: first-launch welcome (`BoardWelcome`) and project board
// with no worker sessions yet (`ProjectBoardEmpty`).
export function BoardWelcome() {
	const { cloneProject, createProject, initializeProjectRepository } = useShell();
	const requestNewTask = useUiStore((state) => state.requestNewTask);
	const completeWelcome = useOnboardingStep("welcome", true);
	// Adding the first project ends the welcome screen, which unmounts this
	// component, so completion is reported from the handlers rather than an effect.
	const done = <A extends unknown[]>(fn: (...args: A) => Promise<void>) => async (...args: A) => {
		await fn(...args);
		completeWelcome();
	};
	return (
		<WelcomePanel>
			<div
				className="flex h-full min-h-0 items-center justify-center overflow-y-auto px-6 py-8"
				data-testid="board-welcome"
			>
				<div className="flex w-full max-w-preview-content flex-col items-center gap-4">
					<CreateProjectFlow
						embedded
						mode="choose"
						onCloneProject={done(cloneProject)}
						onCreateProject={done(createProject)}
						onInitializeProject={done(initializeProjectRepository)}
						onCreateStandaloneAgent={() => {
							completeWelcome();
							requestNewTask(STANDALONE_WORKSPACE_ID);
						}}
					/>
				</div>
			</div>
		</WelcomePanel>
	);
}

/**
 * A project board with no workers offers the orchestrator and a direct task
 * through the same folder cards as Home. Guests get the read-only empty state.
 */
export function ProjectBoardEmpty({
	actions,
	projectActions,
	hostId,
	offer,
	orchestratorStarted = false,
}: {
	actions?: ReactNode;
	projectActions?: ProjectOrchestratorAction;
	hostId?: string;
	offer?: ReactNode;
	orchestratorStarted?: boolean;
}) {
	const { t } = useTranslation();
	const prefersReducedMotion = useReducedMotion() ?? false;

	const orchestratorReply = useOrchestratorReplyState({
		projectId: projectActions?.projectId,
		hostId: projectActions?.hostId ?? hostId,
		orchestrator: projectActions?.orchestrator,
		viewing: false,
	});

	if (projectActions) {
		const {
			orchestrator,
			isSpawning,
			isProjectRestarting,
			isProvisioning,
			spawnError,
			canCreateAsTui,
			openNewTask,
			openOrchestrator,
		} = projectActions;
		const busy = isSpawning || isProjectRestarting || isProvisioning;
		const hasOrchestrator = orchestratorStarted || Boolean(orchestrator);
		const activity = orchestrator ? getAgentActivityView(orchestrator.activity, t).label : undefined;
		const actionLabel = orchestrator ? t("shell.openOrchestrator") : t("shell.spawnOrchestrator");
		const orchestratorAriaLabel = orchestratorReplyLabel(
			activity ? t("shell.orchestratorWithActivity", { activity }) : actionLabel,
			activity && (orchestratorReply === "working" || orchestratorReply === "waiting") ? null : orchestratorReply,
			t,
		);

		return (
			<div
				className="flex h-full min-h-0 flex-col items-center overflow-y-auto p-3.5"
				data-testid="project-board-empty"
			>
				<div className="my-auto flex w-full max-w-[640px] shrink-0 flex-col gap-3">
					{spawnError ? (
						<motion.div
							initial={prefersReducedMotion ? false : { opacity: 0, y: -6 }}
							animate={{ opacity: 1, y: 0 }}
							transition={{ duration: 0.18 }}
							className="flex flex-wrap items-center justify-center gap-2 rounded-(--radius-row) bg-(--group) px-3.5 py-2.5 text-center"
						>
							<TopbarActionError role="status" className="text-caption leading-body" title={spawnError}>
								{spawnError}
							</TopbarActionError>
							{canCreateAsTui ? (
								<Button type="button" size="sm" disabled={busy} onClick={() => openOrchestrator("tui")} variant="primary">
									{t("newTask.createAsTui")}
								</Button>
							) : null}
						</motion.div>
					) : null}

					<div
						className="grid grid-cols-[repeat(auto-fit,minmax(min(100%,16rem),1fr))] gap-3 [--illustrated-card-light-surface:var(--group)]"
						data-testid="board-empty-stage"
					>
						<ProjectSourceCard
							source="orchestrator"
							label={t(hasOrchestrator ? "board.empty.orqWithTitle" : "board.empty.orqTitle")}
							hint={t(hasOrchestrator ? "board.empty.orqWithBody" : "board.empty.orqBody")}
							aria-label={orchestratorAriaLabel}
							aria-busy={busy}
							disabled={busy}
							data-telemetry-id="topbar.open_orchestrator"
							data-testid="board-empty-orchestrator-card"
							onClick={() => openOrchestrator()}
						/>
						<ProjectSourceCard
							source="direct-task"
							label={t("board.empty.directTitle")}
							hint={t("board.empty.directBody")}
							aria-label={t("shell.newTask")}
							disabled={isProjectRestarting || isProvisioning}
							data-telemetry-id="topbar.new_task"
							data-testid="board-empty-task-card"
							onClick={() => openNewTask()}
						/>
					</div>

					{offer ? <div className="w-full">{offer}</div> : null}
				</div>
			</div>
		);
	}

	return (
		<div className="flex h-full min-h-0 items-center justify-center overflow-y-auto" data-testid="project-board-empty">
			<div className="flex w-full max-w-2xl flex-col items-center px-4 pb-empty-offset-y text-center">
				{/* Quiet read-only empty state for guests without launch actions. */}
				<div className="flex w-full max-w-md flex-col items-center">
					<div aria-hidden="true" className="mb-5 grid size-12 place-items-center rounded-(--radius-row) bg-(--group) text-muted-foreground [&_svg]:size-6">
						<LayoutGrid />
					</div>
					<h2 className="text-lg font-medium tracking-tight text-foreground">{t(orchestratorStarted ? "board.empty.titleWithOrchestrator" : "board.empty.title")}</h2>
					<p className="mt-2 text-sm leading-relaxed text-balance text-muted-foreground">{t(orchestratorStarted ? "board.empty.bodyWithOrchestrator" : "board.empty.body")}</p>
					{actions}
				</div>
				{offer}
			</div>
		</div>
	);
}
