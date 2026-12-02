import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { LayoutGrid } from "./app-icons";
import { useOnboardingStep } from "../lib/onboarding-telemetry";
import { useShell } from "../lib/shell-context";
import { CreateProjectFlow } from "./CreateProjectFlow";
import { WelcomePanel } from "./WelcomePanel";
import { useUiStore } from "../stores/ui-store";
import { STANDALONE_WORKSPACE_ID } from "../types/workspace";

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

// The center owns the prominent actions while the header keeps quiet copies.
/**
 * A project board with no worker sessions. The board lists workers only; the
 * orchestrator lives in its own tab, so once it exists the empty board says so
 * instead of reading as if the project had no conversation at all.
 */
export function ProjectBoardEmpty({ actions, offer, orchestratorStarted = false }: { actions: ReactNode; offer?: ReactNode; orchestratorStarted?: boolean }) {
	const { t } = useTranslation();
	return (
		<div className="flex h-full min-h-0 items-center justify-center overflow-y-auto" data-testid="project-board-empty">
			<div className="flex w-full max-w-2xl flex-col items-center px-4 pb-empty-offset-y text-center">
				{/* RapidAuth's Empty: icon tile, title, one muted line, then the actions. */}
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
