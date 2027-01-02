import { useNavigate, useRouterState } from "@tanstack/react-router";
import { useRef, useState, type KeyboardEvent } from "react";
import { useTranslation } from "react-i18next";
import { ChevronDown, ChevronUp, ListTodo, LoaderCircle, MoreVertical, Pencil, Play, Plus, QuestionMark, Trash2, X } from "@/components/app-icons";
import { MAX_SESSION_DISPLAY_NAME_LEN } from "../../hooks/useSessionRename";
import { agentLabel } from "../../lib/agent-options";
import { cn } from "../../lib/utils";
import { AgentAvatar } from "../AgentAvatar";
import { ConfirmDialog } from "../ConfirmDialog";
import { Button } from "../ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from "../ui/dropdown-menu";
import { Input } from "../ui/input";
import { Pressable } from "../ui/pressable";
import { Tooltip, TooltipContent, TooltipTrigger } from "../ui/tooltip";
import { PlanningChatPlans, ROW_FADE_CLASS, ROW_MENU_CLASS } from "./PlanningChatPlans";
import { usePlanningChats, usePlanningIdeas, type PlanningChat, type PlanningIdea } from "./usePlanning";
import { usePlanningChatActions } from "./usePlanningChatActions";

const rowClass =
	"flex min-h-10 min-w-0 flex-1 items-center gap-2.5 rounded-xl px-2.5 text-sm focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring";

type ChatRowProps = {
	projectId: string;
	chat: PlanningChat;
	plans: PlanningIdea[];
	/** The plans could not be listed yet: the row goes by what the chat says. */
	plansUnknown: boolean;
	active: boolean;
	unfolded: boolean;
	activeIdea?: string;
	onOpen: () => void;
	onToggle: () => void;
	onDeleted: () => void;
};

function ChatRow({ projectId, chat, plans, plansUnknown, active, unfolded, activeIdea, onOpen, onToggle, onDeleted }: ChatRowProps) {
	const { t } = useTranslation();
	const { close, resume, remove, rename } = usePlanningChatActions();
	const [draft, setDraft] = useState<string>();
	const [confirming, setConfirming] = useState(false);
	const [menuOpen, setMenuOpen] = useState(false);
	// Rename hands focus to the field, so the closing menu must not take it back.
	const renaming = useRef(false);
	const title = chat.title || t("planning.panel.untitledChat");
	const withAgent = t("planning.panel.chatWith", { agent: agentLabel(chat.harness) });
	const dimmed = chat.closed || chat.implemented;
	const count = plansUnknown ? chat.ideaCount : plans.length;
	const needsYou = plansUnknown ? chat.awaitingAnswer : plans.some((plan) => plan.status === "needs_you");
	const commit = () => {
		if (draft === undefined) return;
		setDraft(undefined);
		void rename(chat, draft);
	};
	const onKeyDown = (event: KeyboardEvent) => {
		if (event.key === "Enter" && !event.nativeEvent.isComposing) commit();
		if (event.key === "Escape") setDraft(undefined);
	};
	const open = unfolded && plans.length > 0;
	return (
		<li className={cn("rounded-xl", open && "bg-(--plan-group)")}>
			<div data-menu-open={menuOpen || undefined} className={cn("group/row flex items-center rounded-xl pr-1", active ? "bg-(--list-row-active)" : "hover:bg-(--list-row-hover)")}>
				{draft === undefined ? (
					<Pressable className={rowClass} data-active={active} aria-current={active ? "page" : undefined} onClick={onOpen}>
						<Tooltip>
							<TooltipTrigger asChild>
								<span className={cn("flex size-4 shrink-0", dimmed && "opacity-50")}>
									<AgentAvatar provider={chat.harness} decorative className="size-4" />
								</span>
							</TooltipTrigger>
							<TooltipContent side="right">{withAgent}</TooltipContent>
						</Tooltip>
						<span className={cn("min-w-0 flex-1 truncate", dimmed ? "text-muted-foreground" : "font-medium text-foreground")} title={title}>
							{title}
						</span>
						<span className="sr-only">{withAgent}</span>
					</Pressable>
				) : (
					<Input
						autoFocus
						aria-label={t("planning.panel.chatName")}
						maxLength={MAX_SESSION_DISPLAY_NAME_LEN}
						value={draft}
						onChange={(event) => setDraft(event.target.value)}
						onKeyDown={onKeyDown}
						onBlur={commit}
						onFocus={(event) => event.target.select()}
					/>
				)}
				{chat.status === "working" ? (
					<span role="img" aria-label={t("planning.panel.working")} className="flex shrink-0 px-1">
						<LoaderCircle aria-hidden="true" className="animate-spin text-status-working motion-reduce:animate-none" />
					</span>
				) : null}
				{/* The options lie over the plans' icon and count, which fade under them. */}
				<div className="relative flex shrink-0">
					{draft === undefined ? (
						<DropdownMenu onOpenChange={setMenuOpen}>
							<Tooltip>
								<TooltipTrigger asChild>
									<DropdownMenuTrigger asChild>
										<Button
											type="button"
											variant="quiet"
											size="icon-xs"
											aria-label={t("planning.panel.chatOptions", { title })}
											className={cn(ROW_MENU_CLASS, count > 0 && "absolute inset-y-0 left-0.5 z-10 my-auto")}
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
								<DropdownMenuItem
									onSelect={() => {
										renaming.current = true;
										setDraft(chat.title);
									}}
								>
									<Pencil aria-hidden="true" />
									{t("planning.panel.renameChat")}
								</DropdownMenuItem>
								{chat.implemented ? null : chat.closed ? (
									<DropdownMenuItem onSelect={() => resume.mutate(chat, { onSuccess: onOpen })}>
										<Play aria-hidden="true" />
										{t("planning.panel.resume")}
									</DropdownMenuItem>
								) : (
									<DropdownMenuItem onSelect={() => close.mutate(chat)}>
										<X aria-hidden="true" />
										{t("planning.panel.close")}
									</DropdownMenuItem>
								)}
								<DropdownMenuSeparator />
								<DropdownMenuItem variant="destructive" onSelect={() => setConfirming(true)}>
									<Trash2 aria-hidden="true" />
									{t("planning.panel.deleteChat")}
								</DropdownMenuItem>
							</DropdownMenuContent>
						</DropdownMenu>
					) : null}
					{count > 0 ? (
						<Pressable
							type="button"
							aria-expanded={unfolded}
							aria-label={t(needsYou ? "planning.panel.plansOfNeedsYou" : "planning.panel.plansOf", { title, count })}
							className="flex h-8 shrink-0 items-center gap-1 rounded-(--radius-control) px-1.5 text-xs text-muted-foreground tabular-nums hover:text-foreground focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring disabled:pointer-events-none disabled:opacity-50 [&_svg]:shrink-0"
							disabled={plansUnknown}
							onClick={onToggle}
						>
							<span data-row-fade="" className={cn("flex items-center gap-1", draft === undefined && ROW_FADE_CLASS)}>
								{needsYou && !unfolded ? (
									<QuestionMark aria-hidden="true" data-needs-you="" className="text-status-in-review" />
								) : (
									<ListTodo aria-hidden="true" />
								)}
								{count}
							</span>
							{unfolded ? <ChevronUp aria-hidden="true" /> : <ChevronDown aria-hidden="true" />}
						</Pressable>
					) : null}
				</div>
			</div>
			{open ? <PlanningChatPlans projectId={projectId} plans={plans} activeIdea={activeIdea} /> : null}
			<ConfirmDialog
				open={confirming}
				onOpenChange={(next) => {
					setConfirming(next);
					if (!next) remove.reset();
				}}
				title={t("planning.panel.deleteChatTitle", { title })}
				description={t("planning.panel.deleteChatDescription")}
				confirmLabel={t("planning.panel.delete")}
				destructive
				busy={remove.isPending}
				error={remove.isError ? t("planning.panel.actionFailed") : null}
				onConfirm={() =>
					remove.mutate(chat, {
						onSuccess: () => {
							setConfirming(false);
							onDeleted();
						},
					})
				}
			/>
		</li>
	);
}

/** The fixed column of planning: new chat, every plan and the conversations. */
export function PlanningChatList({ projectId }: { projectId: string }) {
	const { t } = useTranslation();
	const navigate = useNavigate();
	const pathname = useRouterState({ select: (state) => state.location.pathname });
	const chats = usePlanningChats(projectId);
	const ideas = usePlanningIdeas(projectId);
	const segments = pathname.split("/").filter(Boolean);
	const section = segments[segments.indexOf("planning") + 1];
	const last = decodeURIComponent(segments.at(-1) ?? "");
	const activeChat = section === "chats" ? last : undefined;
	const activeIdea = section === "ideas" ? last : undefined;
	// The conversation on screen, or the one the open document came from.
	const current = activeChat ?? ideas.data?.find((idea) => idea.id === activeIdea)?.chatSessionId ?? undefined;
	// What the person unfolded or folded, for as long as the same one is current.
	const [choice, setChoice] = useState<{ at?: string; id: string | null }>();
	const unfolded = choice && choice.at === current ? choice.id : current;
	const params = { projectId };
	const goWall = () => void navigate({ to: "/projects/$projectId/planning", params });
	// In the order they came up in the chat.
	const plansOf = (sessionId: string) =>
		(ideas.data ?? []).filter((idea) => idea.chatSessionId === sessionId).sort((a, b) => a.createdAt.localeCompare(b.createdAt));
	return (
		<nav
			aria-label={t("planning.panel.chatsNav")}
			className="flex w-54 shrink-0 flex-col gap-1 overflow-y-auto rounded-xl bg-(--group) p-2 @4xl:w-68 [--plan-group:color-mix(in_srgb,var(--piece)_50%,var(--group))]"
		>
			<Button
				type="button"
				variant="secondary"
				className="w-full shrink-0 justify-start"
				onClick={() => void navigate({ to: "/projects/$projectId/planning/new", params })}
			>
				<Plus aria-hidden="true" />
				{t("planning.panel.newChat")}
			</Button>
			<Pressable
				className={cn(rowClass, "shrink-0 flex-none", section === undefined ? "bg-(--list-row-active)" : "hover:bg-(--list-row-hover)")}
				aria-current={section === undefined ? "page" : undefined}
				onClick={goWall}
			>
				<ListTodo aria-hidden="true" className="shrink-0 text-muted-foreground" />
				<span className="min-w-0 flex-1 truncate text-foreground">{t("planning.panel.allPlans")}</span>
				<span className="text-xs text-muted-foreground tabular-nums">{ideas.data?.length ?? "…"}</span>
			</Pressable>
			{ideas.isError && !chats.isError ? (
				<div role="alert" className="flex flex-col items-start gap-1 px-2.5 py-2 text-xs text-destructive">
					{t("planning.panel.plansFailed")}
					<Button type="button" size="xs" variant="secondary" onClick={() => void ideas.refetch()}>
						{t("planning.panel.retry")}
					</Button>
				</div>
			) : null}
			{chats.isError ? (
				<div role="alert" className="flex flex-col items-start gap-1 px-2.5 py-2 text-xs text-destructive">
					{t("planning.panel.chatsFailed")}
					<Button type="button" size="xs" variant="secondary" onClick={() => {
							void chats.refetch();
							if (ideas.isError) void ideas.refetch();
						}}>
						{t("planning.panel.retry")}
					</Button>
				</div>
			) : chats.isPending ? (
				<p role="status" className="px-2.5 py-2 text-xs text-muted-foreground">{t("planning.panel.loading")}</p>
			) : chats.data.length === 0 ? (
				<p className="px-2.5 py-2 text-xs text-muted-foreground">{t("planning.panel.noChats")}</p>
			) : (
				<section aria-label={t("planning.panel.conversations")}>
					<h2 className="px-2.5 pt-3 pb-1 text-xs text-muted-foreground">{t("planning.panel.conversations")}</h2>
					<ul className="flex flex-col gap-0.5">
						{chats.data.map((chat) => (
							<ChatRow
								key={chat.sessionId}
								projectId={projectId}
								chat={chat}
								plans={plansOf(chat.sessionId)}
								plansUnknown={ideas.data === undefined}
								active={chat.sessionId === activeChat}
								activeIdea={activeIdea}
								unfolded={chat.sessionId === unfolded}
								onOpen={() => {
									setChoice({ at: current, id: chat.sessionId });
									void navigate({ to: "/projects/$projectId/planning/chats/$sessionId", params: { projectId, sessionId: chat.sessionId } });
								}}
								onToggle={() => setChoice({ at: current, id: chat.sessionId === unfolded ? null : chat.sessionId })}
								onDeleted={() => {
									if (chat.sessionId === activeChat) goWall();
								}}
							/>
						))}
					</ul>
				</section>
			)}
		</nav>
	);
}
