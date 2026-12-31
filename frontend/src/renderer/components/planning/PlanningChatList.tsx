import { useNavigate, useRouterState } from "@tanstack/react-router";
import { useRef, useState, type KeyboardEvent, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Check, Lightbulb, LoaderCircle, MessageSquare, MoreVertical, Pencil, Play, Plus, QuestionMark, Trash2, X } from "@/components/app-icons";
import { MAX_SESSION_DISPLAY_NAME_LEN } from "../../hooks/useSessionRename";
import { cn } from "../../lib/utils";
import { ConfirmDialog } from "../ConfirmDialog";
import { Button } from "../ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "../ui/dropdown-menu";
import { Input } from "../ui/input";
import { Pressable } from "../ui/pressable";
import { Tooltip, TooltipContent, TooltipTrigger } from "../ui/tooltip";
import { usePlanningChats, usePlanningIdeas, type PlanningChat } from "./usePlanning";
import { usePlanningChatActions } from "./usePlanningChatActions";

const rowClass =
	"flex w-full min-w-0 items-start gap-2.5 rounded-lg px-2.5 py-2 hover:bg-(--list-row-hover) focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring data-[active=true]:bg-(--list-row-active)";

function Row({ icon, title, detail, active, onPress, trailing }: { icon: ReactNode; title: string; detail: string; active: boolean; onPress: () => void; trailing?: boolean }) {
	return (
		<Pressable className={cn(rowClass, trailing && "group-focus-within/chat:pr-9 group-hover/chat:pr-9")} data-active={active} aria-current={active ? "page" : undefined} onClick={onPress}>
			<span className="mt-0.5 flex size-4 shrink-0 items-center justify-center text-muted-foreground">{icon}</span>
			<span className="flex min-w-0 flex-col">
				<span className="truncate text-sm text-foreground" title={title}>{title}</span>
				<span className="truncate text-xs text-muted-foreground">{detail}</span>
			</span>
		</Pressable>
	);
}

function ChatIcon({ chat }: { chat: PlanningChat }) {
	switch (chat.status) {
		case "needs_you":
			return <QuestionMark aria-hidden="true" className="text-status-in-review" />;
		case "working":
			return <LoaderCircle aria-hidden="true" className="animate-spin text-status-working motion-reduce:animate-none" />;
		case "closed":
			return <Check aria-hidden="true" />;
		default:
			return <MessageSquare aria-hidden="true" />;
	}
}

function ChatRow({ chat, active, onOpen, onDeleted }: { chat: PlanningChat; active: boolean; onOpen: () => void; onDeleted: () => void }) {
	const { t } = useTranslation();
	const { close, resume, remove, rename } = usePlanningChatActions();
	const [draft, setDraft] = useState<string>();
	const [confirming, setConfirming] = useState(false);
	// Rename hands focus to the field, so the closing menu must not take it back.
	const renaming = useRef(false);
	const title = chat.title || t("planning.panel.untitledChat");
	const count = t("planning.panel.ideaCount", { count: chat.ideaCount });
	const detail =
		chat.status === "needs_you"
			? t("planning.panel.detailNeedsYou", { ideas: count })
			: chat.status === "working"
				? t("planning.panel.detailWorking", { ideas: count })
				: count;
	const commit = () => {
		if (draft === undefined) return;
		setDraft(undefined);
		void rename(chat, draft);
	};
	const onKeyDown = (event: KeyboardEvent) => {
		if (event.key === "Enter" && !event.nativeEvent.isComposing) commit();
		if (event.key === "Escape") setDraft(undefined);
	};
	return (
		<li className="group/chat relative">
			{draft === undefined ? (
				<Row icon={<ChatIcon chat={chat} />} title={title} detail={detail} active={active} onPress={onOpen} trailing />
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
			{draft === undefined ? (
				<DropdownMenu>
					<Tooltip>
						<TooltipTrigger asChild>
							<DropdownMenuTrigger asChild>
								<Button
									type="button"
									variant="quiet"
									size="icon-xs"
									aria-label={t("planning.panel.chatOptions", { title })}
									className="absolute top-1/2 right-1.5 -translate-y-1/2 opacity-0 group-focus-within/chat:opacity-100 group-hover/chat:opacity-100 data-[state=open]:opacity-100"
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
							{t("planning.panel.rename")}
						</DropdownMenuItem>
						{chat.closed ? (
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
						<DropdownMenuItem variant="destructive" onSelect={() => setConfirming(true)}>
							<Trash2 aria-hidden="true" />
							{t("planning.panel.delete")}
						</DropdownMenuItem>
					</DropdownMenuContent>
				</DropdownMenu>
			) : null}
			<ConfirmDialog
				open={confirming}
				onOpenChange={(open) => {
					setConfirming(open);
					if (!open) remove.reset();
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

/** The fixed column of planning: new chat, every idea, open chats and closed ones. */
export function PlanningChatList({ projectId }: { projectId: string }) {
	const { t } = useTranslation();
	const navigate = useNavigate();
	const pathname = useRouterState({ select: (state) => state.location.pathname });
	const chats = usePlanningChats(projectId);
	const ideas = usePlanningIdeas(projectId);
	const segments = pathname.split("/").filter(Boolean);
	const section = segments[segments.indexOf("planning") + 1];
	const activeChat = section === "chats" ? decodeURIComponent(segments.at(-1) ?? "") : undefined;
	const open = (chats.data ?? []).filter((chat) => !chat.closed);
	const closed = (chats.data ?? []).filter((chat) => chat.closed);
	const params = { projectId };
	const openChat = (sessionId: string) =>
		void navigate({ to: "/projects/$projectId/planning/chats/$sessionId", params: { projectId, sessionId } });
	const goWall = () => void navigate({ to: "/projects/$projectId/planning", params });
	const openCount = open.length + (section === "new" ? 1 : 0);
	const rows = (list: PlanningChat[]) =>
		list.map((chat) => (
			<ChatRow
				key={chat.sessionId}
				chat={chat}
				active={chat.sessionId === activeChat}
				onOpen={() => openChat(chat.sessionId)}
				onDeleted={() => {
					if (chat.sessionId === activeChat) goWall();
				}}
			/>
		));
	return (
		<nav aria-label={t("planning.panel.chatsNav")} className="flex w-44 shrink-0 flex-col gap-1 @4xl:w-54 overflow-y-auto rounded-xl bg-(--group) p-2">
			<Button type="button" variant="primary" className="w-full shrink-0" onClick={() => void navigate({ to: "/projects/$projectId/planning/new", params })}>
				<Plus aria-hidden="true" />
				{t("planning.panel.newChat")}
			</Button>
			<div className="mt-1">
				<Row
					icon={<Lightbulb aria-hidden="true" />}
					title={t("planning.panel.allIdeas")}
					detail={ideas.data ? t("planning.panel.ideaCount", { count: ideas.data.length }) : "…"}
					active={section === undefined}
					onPress={goWall}
				/>
			</div>
			{chats.isError ? (
				<div role="alert" className="flex flex-col items-start gap-1 px-2.5 py-2 text-xs text-destructive">
					{t("planning.panel.chatsFailed")}
					<Button type="button" size="xs" variant="secondary" onClick={() => void chats.refetch()}>
						{t("planning.panel.retry")}
					</Button>
				</div>
			) : chats.isPending ? (
				<p role="status" className="px-2.5 py-2 text-xs text-muted-foreground">{t("planning.panel.loading")}</p>
			) : null}
			{openCount > 0 ? (
				<section aria-label={t("planning.panel.yourChats")}>
					<h2 className="px-2.5 pt-3 pb-1 text-xs text-muted-foreground">
						{t("planning.panel.yourChats")} {openCount}
					</h2>
					<ul className="flex flex-col gap-0.5">
						{section === "new" ? (
							<li>
								<Row icon={<MessageSquare aria-hidden="true" />} title={t("planning.panel.draftChat")} detail={t("planning.panel.draftChatDetail")} active onPress={() => {}} />
							</li>
						) : null}
						{rows(open)}
					</ul>
				</section>
			) : chats.isSuccess && closed.length === 0 ? (
				<p className="px-2.5 py-2 text-xs text-muted-foreground">{t("planning.panel.noChats")}</p>
			) : null}
			{closed.length > 0 ? (
				<section aria-label={t("planning.panel.closed")}>
					<h2 className="px-2.5 pt-3 pb-1 text-xs text-muted-foreground">
						{t("planning.panel.closed")} {closed.length}
					</h2>
					<ul className="flex flex-col gap-0.5">{rows(closed)}</ul>
				</section>
			) : null}
		</nav>
	);
}
