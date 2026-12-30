import { Link } from "@tanstack/react-router";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { FileText } from "@/components/app-icons";
import { Button } from "../ui/button";
import { Checkbox } from "../ui/checkbox";
import { IdeaLaunchActions } from "./IdeaLaunchActions";
import { IdeaStatusBadge } from "./IdeaStatusBadge";
import { usePlanningIdeas } from "./usePlanning";

/** The ideas of one chat, to read and to choose which to launch. */
export function PlanningChatIdeas({ projectId, sessionId }: { projectId: string; sessionId: string }) {
	const { t } = useTranslation();
	// In the order they came up in the chat, so a card never jumps while the agent saves.
	const read = usePlanningIdeas(projectId);
	const ideas = (read.data ?? [])
		.filter((idea) => idea.chatSessionId === sessionId)
		.sort((a, b) => a.createdAt.localeCompare(b.createdAt));
	const [chosen, setChosen] = useState<ReadonlySet<string>>(new Set());
	const selected = ideas.filter((idea) => chosen.has(idea.id));
	const toggle = (id: string, on: boolean) => {
		setChosen((current) => {
			const next = new Set(current);
			if (on) next.add(id);
			else next.delete(id);
			return next;
		});
	};
	const title = t("planning.chat.ideas");
	return (
		<aside aria-label={title} className="flex w-68 shrink-0 flex-col rounded-2xl bg-raised">
			<h2 className="px-4 pb-2 pt-4 text-sm font-semibold text-foreground">
				{title} {read.data ? <span className="font-normal text-muted-foreground">{ideas.length}</span> : null}
			</h2>
			<ul className="board-scrollbar flex min-h-0 flex-1 flex-col gap-2 overflow-y-auto px-3 pb-2">
				{ideas.map((idea) => (
					<li key={idea.id} className="flex flex-col gap-2 rounded-xl bg-card p-3">
						<div className="flex items-start justify-between gap-2">
							<IdeaStatusBadge status={idea.status} />
							<Checkbox
								aria-label={t("planning.chat.selectIdea", { title: idea.title })}
								checked={chosen.has(idea.id)}
								onCheckedChange={(on) => toggle(idea.id, on === true)}
							/>
						</div>
						<h3 className="text-sm font-medium text-foreground">{idea.title}</h3>
						{idea.summary ? <p className="text-caption text-muted-foreground">{idea.summary}</p> : null}
						<Link
							to="/projects/$projectId/planning/ideas/$ideaId"
							params={{ projectId, ideaId: idea.id }}
							className="flex items-center gap-1.5 self-start rounded-sm text-caption text-muted-foreground hover:text-foreground"
						>
							<FileText aria-hidden="true" className="size-3.5" />
							{t("planning.chat.viewDocument")}
						</Link>
					</li>
				))}
				{read.isPending ? (
					<li role="status" className="px-1 text-caption text-muted-foreground">{t("planning.panel.loading")}</li>
				) : read.isError && !read.data ? (
					<li role="alert" className="flex flex-col items-start gap-2 px-1 text-caption text-destructive">
						{t("planning.panel.ideasFailed")}
						<Button type="button" size="sm" variant="secondary" onClick={() => void read.refetch()}>
							{t("planning.panel.retry")}
						</Button>
					</li>
				) : ideas.length === 0 ? (
					<li className="px-1 text-caption text-muted-foreground">{t("planning.chat.noIdeas")}</li>
				) : null}
			</ul>
			<div className="flex flex-col gap-2 px-3 pb-3">
				{selected.length > 0 ? <p className="px-1 text-caption text-muted-foreground">{t("planning.chat.selected", { count: selected.length })}</p> : null}
				<IdeaLaunchActions ideas={selected} layout="panel" />
			</div>
		</aside>
	);
}
