import { useNavigate } from "@tanstack/react-router";
import { useState, type FormEvent } from "react";
import { useTranslation } from "react-i18next";
import { FileText, MessageSquare, MoreVertical } from "@/components/app-icons";
import { formatTimeCompact } from "../../lib/format-time";
import { cn } from "../../lib/utils";
import { useUiStore } from "../../stores/ui-store";
import { ConfirmDialog } from "../ConfirmDialog";
import { Button } from "../ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "../ui/dropdown-menu";
import { Input } from "../ui/input";
import { Pressable } from "../ui/pressable";
import { Tooltip, TooltipContent, TooltipTrigger } from "../ui/tooltip";
import { IdeaLaunchActions } from "./IdeaLaunchActions";
import { IDEA_STATUS } from "./presentation";
import { useAnswerPlanningQuestion, useDeletePlanningIdea, useSetPlanningIdeaDone, type PlanningIdea } from "./usePlanning";

/** The oldest unanswered question, answered in place. */
function PendingQuestion({ idea }: { idea: PlanningIdea }) {
	const { t } = useTranslation();
	const answer = useAnswerPlanningQuestion(idea.id);
	const [text, setText] = useState("");
	const question = idea.questions.find((candidate) => !candidate.answeredAt);
	// Once answered it leaves the card, before the next read of the ideas lands.
	if (!question || (answer.isSuccess && answer.variables.questionId === question.id)) return null;
	const send = (value: string) => {
		if (answer.isPending || !value.trim()) return;
		answer.mutate({ questionId: question.id, answer: value.trim() }, { onSuccess: () => setText("") });
	};
	const submit = (event: FormEvent) => {
		event.preventDefault();
		send(text);
	};
	return (
		<div className="flex flex-col gap-2 rounded-lg bg-foreground/5 p-3">
			<p className="text-sm break-words text-foreground">{question.text}</p>
			{question.options.length > 0 ? (
				<div className="flex flex-wrap gap-1.5">
					{question.options.map((option) => (
						// A choice sits a tone below its question's box, as the card does.
						<Pressable
							key={option}
							disabled={answer.isPending}
							className="min-h-8 max-w-full rounded-(--radius-control) bg-(--group) px-3 py-1 text-sm break-words text-foreground hover:bg-(--list-row-hover) focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring disabled:opacity-50"
							onClick={() => send(option)}
						>
							{option}
						</Pressable>
					))}
				</div>
			) : (
				<form className="flex gap-1.5" onSubmit={submit}>
					<Input aria-label={t("planning.panel.answerFor", { question: question.text })} placeholder={t("planning.panel.answerPlaceholder")} value={text} disabled={answer.isPending} onChange={(event) => setText(event.target.value)} />
					<Button type="submit" size="sm" variant="secondary" disabled={answer.isPending || !text.trim()}>
						{t("planning.panel.answer")}
					</Button>
				</form>
			)}
			{answer.isError ? <p role="alert" className="text-xs text-destructive">{t("planning.panel.answerFailed")}</p> : null}
		</div>
	);
}

export function IdeaCard({ idea }: { idea: PlanningIdea }) {
	const { t } = useTranslation();
	const navigate = useNavigate();
	const setDone = useSetPlanningIdeaDone(idea.id);
	const remove = useDeletePlanningIdea();
	const [confirming, setConfirming] = useState(false);
	const status = IDEA_STATUS[idea.status];
	const openDocument = () =>
		void navigate({ to: "/projects/$projectId/planning/ideas/$ideaId", params: { projectId: idea.projectId, ideaId: idea.id } });
	const chatId = idea.chatSessionId;
	const openChat = () => {
		if (chatId) void navigate({ to: "/projects/$projectId/planning/chats/$sessionId", params: { projectId: idea.projectId, sessionId: chatId } });
	};
	const toggleDone = () =>
		setDone.mutate(!idea.doneAt, { onError: () => useUiStore.getState().showGlobalToast(t("planning.panel.actionFailed")) });
	const issue = idea.issue ? `#${idea.issue.number}` : "";
	const origin = chatId ? [idea.chatTitle, issue].filter(Boolean).join(" · ") : issue ? t("planning.panel.fromIssue", { issue }) : "";
	return (
		<article aria-label={idea.title} className="mb-3 flex break-inside-avoid flex-col gap-3 rounded-xl bg-(--group) p-4">
			<header className="flex items-center justify-between gap-2">
				<span className={cn("inline-flex h-6 items-center gap-1.5 rounded-full px-2.5 text-xs font-medium", status.tone)}>
					{status.Icon ? <status.Icon aria-hidden="true" className={cn(status.spin && "animate-spin motion-reduce:animate-none")} /> : <span aria-hidden="true" className="size-1.5 rounded-full bg-current" />}
					{t(status.label)}
				</span>
				<time dateTime={idea.updatedAt} className="shrink-0 text-xs tabular-nums text-muted-foreground">
					{formatTimeCompact(idea.updatedAt)}
				</time>
			</header>
			<div className="flex flex-col gap-1.5">
				<h3 className="text-body font-medium break-words text-foreground">{idea.title}</h3>
				{idea.summary ? <p className="line-clamp-5 text-sm break-words text-muted-foreground">{idea.summary}</p> : null}
			</div>
			<PendingQuestion idea={idea} />
			{idea.status === "running" && idea.progress && idea.progress.total > 0 ? (
				<div className="flex flex-col gap-1.5">
					<div role="progressbar" aria-valuemin={0} aria-valuemax={idea.progress.total} aria-valuenow={idea.progress.done} className="h-1 overflow-hidden rounded-full bg-foreground/10">
						<div className="h-full rounded-full bg-status-working" style={{ width: `${(idea.progress.done / idea.progress.total) * 100}%` }} />
					</div>
					<p className="text-xs tabular-nums text-muted-foreground">{t("planning.panel.progress", { done: idea.progress.done, total: idea.progress.total })}</p>
				</div>
			) : null}
			{idea.status === "ready" || idea.status === "running" ? <IdeaLaunchActions ideas={[idea]} layout="card" /> : null}
			<footer className="flex items-center gap-1">
				{chatId ? (
					<Button type="button" variant="quiet" size="xs" className="-ml-2 min-w-0 shrink" aria-label={t("planning.panel.goToChatNamed", { title: idea.chatTitle })} onClick={openChat}>
						<MessageSquare aria-hidden="true" />
						<span className="truncate">{origin}</span>
					</Button>
				) : origin ? (
					<span className="min-w-0 truncate text-xs text-muted-foreground">{origin}</span>
				) : null}
				<div className="ml-auto flex shrink-0 items-center">
					<Tooltip>
						<TooltipTrigger asChild>
							<Button type="button" variant="quiet" size="icon-xs" aria-label={t("planning.panel.openDocumentNamed", { title: idea.title })} onClick={openDocument}>
								<FileText aria-hidden="true" />
							</Button>
						</TooltipTrigger>
						<TooltipContent>{t("planning.panel.openDocument")}</TooltipContent>
					</Tooltip>
					<DropdownMenu>
						<Tooltip>
							<TooltipTrigger asChild>
								<DropdownMenuTrigger asChild>
									<Button type="button" variant="quiet" size="icon-xs" aria-label={t("planning.panel.ideaOptions", { title: idea.title })}>
										<MoreVertical aria-hidden="true" />
									</Button>
								</DropdownMenuTrigger>
							</TooltipTrigger>
							<TooltipContent>{t("planning.panel.options")}</TooltipContent>
						</Tooltip>
						<DropdownMenuContent align="end">
							<DropdownMenuItem onSelect={openDocument}>{t("planning.panel.openDocument")}</DropdownMenuItem>
							{chatId ? <DropdownMenuItem onSelect={openChat}>{t("planning.panel.goToChat")}</DropdownMenuItem> : null}
							{idea.doneAt || idea.status !== "done" ? (
								<DropdownMenuItem onSelect={toggleDone}>{idea.doneAt ? t("planning.panel.unmarkDone") : t("planning.panel.markDone")}</DropdownMenuItem>
							) : null}
							<DropdownMenuItem variant="destructive" onSelect={() => setConfirming(true)}>
								{t("planning.panel.delete")}
							</DropdownMenuItem>
						</DropdownMenuContent>
					</DropdownMenu>
				</div>
			</footer>
			<ConfirmDialog
				open={confirming}
				onOpenChange={(open) => {
					setConfirming(open);
					if (!open) remove.reset();
				}}
				title={t("planning.panel.deleteIdeaTitle", { title: idea.title })}
				description={t("planning.panel.deleteIdeaDescription")}
				confirmLabel={t("planning.panel.delete")}
				destructive
				busy={remove.isPending}
				error={remove.isError ? t("planning.panel.actionFailed") : null}
				onConfirm={() => remove.mutate(idea.id, { onSuccess: () => setConfirming(false) })}
			/>
		</article>
	);
}
