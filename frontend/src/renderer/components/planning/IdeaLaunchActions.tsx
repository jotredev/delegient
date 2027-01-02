import { useNavigate } from "@tanstack/react-router";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "../ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "../ui/dropdown-menu";
import { runningSession } from "./IdeaLaunch";
import { usePlanLaunch } from "./usePlanLaunch";
import { useWorkerBlocked } from "./useWorkerBlocked";
import type { PlanningIdea } from "./usePlanning";

/** What a card and a plan's document offer to do with it. */
export function IdeaLaunchActions({ idea, layout }: { idea: PlanningIdea; layout: "card" | "panel" }) {
	const { t } = useTranslation();
	const navigate = useNavigate();
	const launch = usePlanLaunch(idea);
	const worker = useWorkerBlocked(idea);
	const [open, setOpen] = useState(false);
	const running = runningSession(idea);
	// A queued or implemented plan offers nothing.
	if (idea.status === "queued" || idea.status === "done") return launch.dialog;

	const show = (next: boolean) => {
		if (!next) return setOpen(false);
		void worker.read().then(() => setOpen(true));
	};
	return (
		<div className="flex min-w-0 flex-col gap-2" data-layout={layout}>
			{/* One row in both layouts; the buttons stack only where they do not fit. */}
			<div className="flex flex-wrap gap-2">
				{running ? (
					<Button
						type="button"
						size="sm"
						className={layout === "panel" ? "flex-1" : undefined}
						onClick={() =>
							void navigate({
								to: "/projects/$projectId/sessions/$sessionId",
								params: { projectId: idea.projectId, sessionId: running.sessionId },
							})
						}
					>
						{t(running.target === "worker" ? "planning.launch.viewWorker" : "planning.launch.view")}
					</Button>
				) : (
					<>
						{idea.issue ? null : (
							<Button type="button" variant="outline" size="sm" className="flex-1" disabled={launch.busy} onClick={launch.createIssue}>
								{t("planning.launch.createIssues")}
							</Button>
						)}
						<DropdownMenu open={open} onOpenChange={show}>
							<DropdownMenuTrigger asChild>
								<Button type="button" size="sm" className="flex-1" disabled={launch.busy}>
									{launch.opening ? t("planning.launch.opening") : t("planning.launch.startShort")}
								</Button>
							</DropdownMenuTrigger>
							<DropdownMenuContent align="end">
								<DropdownMenuItem onSelect={() => launch.start("orchestrator")}>
									<span className="flex flex-col">
										{t("planning.launch.withOrchestrator")}
										<span className="text-caption text-muted-foreground">{t("planning.launch.withOrchestratorHint")}</span>
									</span>
								</DropdownMenuItem>
								<DropdownMenuItem disabled={Boolean(worker.blocked)} onSelect={() => launch.start("worker")}>
									<span className="flex flex-col">
										{t("planning.launch.withWorker")}
										<span className="text-caption text-muted-foreground">
											{worker.blocked ?? t("planning.launch.withWorkerHint")}
										</span>
									</span>
								</DropdownMenuItem>
							</DropdownMenuContent>
						</DropdownMenu>
					</>
				)}
			</div>
			{launch.error ? (
				<p role="alert" className="text-caption text-error">
					{launch.error}
				</p>
			) : null}
			{launch.dialog}
		</div>
	);
}
