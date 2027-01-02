import { useNavigate } from "@tanstack/react-router";
import gsap from "gsap";
import { useReducedMotion } from "motion/react";
import { useId, useLayoutEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Bot, CircleDot, Download, Eye, ListTodo, MoreVertical, Pencil, Trash2, Workflow } from "@/components/app-icons";
import { apiClient } from "../../lib/api-client";
import { apiErrorException } from "../../lib/api-error-exception";
import { aoBridge } from "../../lib/bridge";
import { cn } from "../../lib/utils";
import { useUiStore } from "../../stores/ui-store";
import { ConfirmDialog } from "../ConfirmDialog";
import { Button } from "../ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuLabel, DropdownMenuSeparator, DropdownMenuTrigger } from "../ui/dropdown-menu";
import { Input } from "../ui/input";
import { Pressable } from "../ui/pressable";
import { Tooltip, TooltipContent, TooltipTrigger } from "../ui/tooltip";
import { runningSession } from "./IdeaLaunch";
import { PLAN_STATUS_LABEL, PlanSteps } from "./PlanSteps";
import { usePlanLaunch } from "./usePlanLaunch";
import { useWorkerBlocked } from "./useWorkerBlocked";
import { useDeletePlanningIdea, useUpdatePlanningIdea, type PlanningIdea } from "./usePlanning";

/**
 * A row's options show on hover, keyboard focus or while their menu is open; unseen,
 * they take no clicks. Only opacity changes, so nothing shifts. The row says which
 * through data attributes: group-has-* would restyle the app on every DOM change.
 */
export const ROW_MENU_CLASS =
	"shrink-0 pointer-events-none opacity-0 group-hover/row:pointer-events-auto group-hover/row:opacity-100 group-data-[focus-visible-within]/row:pointer-events-auto group-data-[focus-visible-within]/row:opacity-100 aria-expanded:pointer-events-auto aria-expanded:opacity-100";

/** What the options lie over fades out, and lets the clicks through to them, exactly when they show. */
export const ROW_FADE_CLASS =
	"group-hover/row:pointer-events-none group-hover/row:opacity-0 group-data-[focus-visible-within]/row:pointer-events-none group-data-[focus-visible-within]/row:opacity-0 group-data-[menu-open]/row:pointer-events-none group-data-[menu-open]/row:opacity-0";

async function downloadPlan(plan: PlanningIdea) {
	const { data, error } = await apiClient.GET("/api/v1/planning/ideas/{ideaId}", { params: { path: { ideaId: plan.id } } });
	if (error || !data) throw apiErrorException(error);
	await aoBridge.planningDocument({ action: "save", ideaId: plan.id, title: data.idea.title, content: data.idea.document });
}

function PlanRow({ projectId, plan, active }: { projectId: string; plan: PlanningIdea; active: boolean }) {
	const { t } = useTranslation();
	const navigate = useNavigate();
	const update = useUpdatePlanningIdea(plan.id);
	const remove = useDeletePlanningIdea();
	const [draft, setDraft] = useState<string>();
	const [confirming, setConfirming] = useState(false);
	const [menuOpen, setMenuOpen] = useState(false);
	// Rename hands focus to the field, so the closing menu must not take it back.
	const renaming = useRef(false);
	const failed = () => useUiStore.getState().showGlobalToast(t("planning.panel.actionFailed"));
	// A menu closes on choosing, so its failures are toasts.
	const launch = usePlanLaunch(plan, (message) => useUiStore.getState().showGlobalToast(message));
	const worker = useWorkerBlocked(plan);
	const running = runningSession(plan);
	const canCreateIssue = !plan.issue && (plan.status === "idea" || plan.status === "needs_you" || plan.status === "ready");
	const launchable = plan.status === "ready";
	const showMenu = (next: boolean) => {
		if (!next || !launchable) return setMenuOpen(next);
		void worker.read().then(() => setMenuOpen(true));
	};
	const open = () => void navigate({ to: "/projects/$projectId/planning/ideas/$ideaId", params: { projectId, ideaId: plan.id } });
	const leaveDocument = () =>
		void (plan.chatSessionId
			? navigate({ to: "/projects/$projectId/planning/chats/$sessionId", params: { projectId, sessionId: plan.chatSessionId } })
			: navigate({ to: "/projects/$projectId/planning", params: { projectId } }));
	const commit = () => {
		if (draft === undefined) return;
		setDraft(undefined);
		const title = draft.trim();
		if (title && title !== plan.title) update.mutate({ version: plan.version, title }, { onError: failed });
	};
	return (
		<li data-plan-row="" data-menu-open={menuOpen || undefined} className="group/row relative flex min-h-9 items-center">
			{draft === undefined ? (
				<>
					<Tooltip>
						<TooltipTrigger asChild>
							<Pressable
								className={cn(
									"flex min-w-0 flex-1 items-center gap-2.5 self-stretch rounded-(--radius-row) pr-2 pl-2.5 text-caption text-muted-foreground hover:text-foreground focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring",
									active && "font-medium text-foreground",
								)}
								aria-current={active ? "page" : undefined}
								onClick={open}
							>
								<span className="relative flex shrink-0 bg-(--plan-group) py-1">
									<ListTodo aria-hidden="true" />
								</span>
								<span className="min-w-0 flex-1 truncate">{plan.title}</span>
								<span data-row-fade="" className={cn("flex shrink-0", ROW_FADE_CLASS)}>
									<PlanSteps status={plan.status} />
								</span>
							</Pressable>
						</TooltipTrigger>
						<TooltipContent side="right">{`${plan.title} · ${t(PLAN_STATUS_LABEL[plan.status])}`}</TooltipContent>
					</Tooltip>
					<DropdownMenu open={menuOpen} onOpenChange={showMenu}>
						<Tooltip>
							<TooltipTrigger asChild>
								<DropdownMenuTrigger asChild>
									<Button
										type="button"
										variant="quiet"
										size="icon-xs"
										aria-label={t("planning.panel.ideaOptions", { title: plan.title })}
										className={cn(ROW_MENU_CLASS, "absolute inset-y-0 right-0.5 z-10 my-auto")}
									>
										<MoreVertical aria-hidden="true" />
									</Button>
								</DropdownMenuTrigger>
							</TooltipTrigger>
							<TooltipContent>{t("planning.panel.options")}</TooltipContent>
						</Tooltip>
						<DropdownMenuContent
							align="start"
							onCloseAutoFocus={(event) => {
								if (!renaming.current) return;
								renaming.current = false;
								event.preventDefault();
							}}
						>
							{plan.status === "done" ? (
								<>
									<DropdownMenuItem
										onSelect={() => {
											renaming.current = true;
											setDraft(plan.title);
										}}
									>
										<Pencil aria-hidden="true" />
										{t("planning.panel.rename")}
									</DropdownMenuItem>
									<DropdownMenuSeparator />
									<DropdownMenuItem variant="destructive" onSelect={() => setConfirming(true)}>
										<Trash2 aria-hidden="true" />
										{t("planning.panel.delete")}
									</DropdownMenuItem>
								</>
							) : (
								<>
									<DropdownMenuItem onSelect={open}>
										<Eye aria-hidden="true" />
										{t("planning.chat.viewDocument")}
									</DropdownMenuItem>
									<DropdownMenuItem onSelect={() => void downloadPlan(plan).catch(failed)}>
										<Download aria-hidden="true" />
										{t("planning.chat.download")}
									</DropdownMenuItem>
									{canCreateIssue || launchable || running || plan.status === "queued" ? <DropdownMenuSeparator /> : null}
									{plan.status === "queued" ? <DropdownMenuLabel>{t(PLAN_STATUS_LABEL.queued)}</DropdownMenuLabel> : null}
									{running ? (
										<DropdownMenuItem
											onSelect={() =>
												void navigate({
													to: "/projects/$projectId/sessions/$sessionId",
													params: { projectId, sessionId: running.sessionId },
												})
											}
										>
											{running.target === "worker" ? <Bot aria-hidden="true" /> : <Workflow aria-hidden="true" />}
											{t(running.target === "worker" ? "planning.launch.viewWorker" : "planning.launch.view")}
										</DropdownMenuItem>
									) : null}
									{canCreateIssue ? (
										<DropdownMenuItem onSelect={launch.createIssue}>
											<CircleDot aria-hidden="true" />
											{t("planning.launch.createIssues")}
										</DropdownMenuItem>
									) : null}
									{launchable ? (
										<>
											<DropdownMenuItem onSelect={() => launch.start("orchestrator")}>
												<Workflow aria-hidden="true" />
												{t("planning.launch.menuOrchestrator")}
											</DropdownMenuItem>
											<DropdownMenuItem disabled={Boolean(worker.blocked)} onSelect={() => launch.start("worker")}>
												<Bot aria-hidden="true" />
												<span className="flex min-w-0 flex-col">
													{t("planning.launch.menuWorker")}
													{worker.blocked ? <span className="text-caption text-muted-foreground">{worker.blocked}</span> : null}
												</span>
											</DropdownMenuItem>
										</>
									) : null}
								</>
							)}
						</DropdownMenuContent>
					</DropdownMenu>
				</>
			) : (
				<Input
					autoFocus
					aria-label={t("planning.panel.planName")}
					maxLength={200}
					value={draft}
					onChange={(event) => setDraft(event.target.value)}
					onKeyDown={(event) => {
						if (event.key === "Enter" && !event.nativeEvent.isComposing) commit();
						if (event.key === "Escape") setDraft(undefined);
					}}
					onBlur={commit}
					onFocus={(event) => event.target.select()}
				/>
			)}
			{launch.dialog}
			<ConfirmDialog
				open={confirming}
				onOpenChange={(next) => {
					setConfirming(next);
					if (!next) remove.reset();
				}}
				title={t("planning.panel.deleteIdeaTitle", { title: plan.title })}
				description={t("planning.panel.deletePlanDescription")}
				confirmLabel={t("planning.panel.delete")}
				destructive
				busy={remove.isPending}
				error={remove.isError ? t("planning.panel.actionFailed") : null}
				// Not a `mutate` callback: the refreshed list can drop this row before the delete settles.
				onConfirm={() =>
					void remove.mutateAsync(plan.id).then(
						() => {
							setConfirming(false);
							if (active) leaveDocument();
						},
						() => {},
					)
				}
			/>
		</li>
	);
}

/** One conversation's plans, joined by a line that draws down as they come in. */
export function PlanningChatPlans({ projectId, plans, activeIdea }: { projectId: string; plans: PlanningIdea[]; activeIdea?: string }) {
	const { t } = useTranslation();
	const heading = useId();
	const root = useRef<HTMLDivElement>(null);
	const reducedMotion = useReducedMotion() ?? false;
	useLayoutEffect(() => {
		if (reducedMotion || !root.current) return;
		const context = gsap.context(() => {
			gsap.from("[data-plan-line]", { scaleY: 0, transformOrigin: "50% 0", duration: 0.5, ease: "power3.out", clearProps: "transform" });
			gsap.from("[data-plan-row]", { x: -8, opacity: 0, duration: 0.3, stagger: 0.05, ease: "power2.out", clearProps: "transform,opacity" });
		}, root.current);
		return () => context.revert();
	}, [reducedMotion]);
	return (
		<div ref={root} className="px-1 pb-2">
			<h3 id={heading} className="px-2.5 pt-1 pb-1.5 text-xs text-muted-foreground">
				{t("planning.panel.chatPlans", { count: plans.length })}
			</h3>
			<div className="relative">
				{/* Behind the icons, from the first plan's to the last one's. */}
				<span data-plan-line="" aria-hidden="true" className="absolute top-4 bottom-4 left-4 w-px bg-muted-foreground/45" />
				<ul aria-labelledby={heading}>
					{plans.map((plan) => (
						<PlanRow key={plan.id} projectId={projectId} plan={plan} active={plan.id === activeIdea} />
					))}
				</ul>
			</div>
		</div>
	);
}
