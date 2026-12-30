import { useNavigate } from "@tanstack/react-router";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "../ui/button";
import { Segmented, SegmentedItem } from "../ui/segmented";
import type { MessageKey } from "../../i18n";
import { useUiStore } from "../../stores/ui-store";
import { IdeaCard } from "./IdeaCard";
import { IdeaColumns } from "./IdeaColumns";
import { matchesFilter, type IdeaFilter } from "./presentation";
import { SortableIdeas } from "./SortableIdeas";
import { useIdeaOrder, usePlanningIdeas, type PlanningIdea } from "./usePlanning";

const FILTERS: Array<{ value: IdeaFilter; label: MessageKey }> = [
	{ value: "all", label: "planning.panel.filter.all" },
	{ value: "undecided", label: "planning.panel.filter.undecided" },
	{ value: "ready", label: "planning.panel.filter.ready" },
	{ value: "running", label: "planning.panel.filter.running" },
];

function Cards({ ideas }: { ideas: PlanningIdea[] }) {
	return (
		<IdeaColumns order={ideas.map((idea) => idea.id)}>
			{ideas.map((idea) => (
				<div key={idea.id} data-idea-id={idea.id} className="absolute [&>article]:mb-0">
					<IdeaCard idea={idea} />
				</div>
			))}
		</IdeaColumns>
	);
}

export function IdeasWall({ projectId }: { projectId: string }) {
	const { t } = useTranslation();
	const navigate = useNavigate();
	const ideas = usePlanningIdeas(projectId);
	const [filter, setFilter] = useState<IdeaFilter>("all");
	const [showDone, setShowDone] = useState(false);
	const { ideas: all, move } = useIdeaOrder(projectId, ideas.data ?? [], () =>
		useUiStore.getState().showGlobalToast(t("planning.panel.order.failed")),
	);
	const done = all.filter((idea) => idea.status === "done");
	return (
		<div className="flex flex-col gap-3 px-2">
			<div className="flex min-h-10 flex-wrap items-center justify-between gap-2">
				<h2 className="text-subtitle font-medium text-foreground">
					{t("planning.panel.title")} {ideas.data ? <span className="tabular-nums text-muted-foreground">{all.length}</span> : null}
				</h2>
				<Segmented aria-label={t("planning.panel.filter.label")} display="full" value={filter} onValueChange={(next) => setFilter(next as IdeaFilter)} className="w-auto max-w-full overflow-x-auto">
					{FILTERS.map(({ value, label }) => {
						const count = value === "all" ? 0 : all.filter((idea) => matchesFilter(idea, value)).length;
						return (
							<SegmentedItem key={value} value={value} className="flex-none px-3">
								{t(label)}
								{count > 0 ? <span className="ml-1 tabular-nums">{count}</span> : null}
							</SegmentedItem>
						);
					})}
				</Segmented>
			</div>
			{ideas.isPending ? (
				<p role="status" className="text-sm text-muted-foreground">{t("planning.panel.loading")}</p>
			) : ideas.isError ? (
				<div role="alert" className="flex items-center gap-2 text-sm text-destructive">
					{t("planning.panel.ideasFailed")}
					<Button type="button" size="sm" variant="secondary" onClick={() => void ideas.refetch()}>
						{t("planning.panel.retry")}
					</Button>
				</div>
			) : all.length === 0 ? (
				<div className="flex flex-col items-center gap-3 py-16 text-center">
					<p className="text-heading-sm text-foreground">{t("planning.panel.emptyTitle")}</p>
					<p className="max-w-sm text-sm text-muted-foreground">{t("planning.panel.emptyDescription")}</p>
					<Button type="button" variant="secondary" onClick={() => void navigate({ to: "/projects/$projectId/planning/new", params: { projectId } })}>
						{t("planning.panel.newChat")}
					</Button>
				</div>
			) : (
				<SortableIdeas ideas={all} visible={(idea) => matchesFilter(idea, filter)} onMove={move} />
			)}
			{done.length > 0 && filter === "all" ? (
				<div className="flex flex-col gap-3">
					<Button type="button" variant="quiet" size="sm" className="self-start" aria-expanded={showDone} onClick={() => setShowDone((open) => !open)}>
						{showDone ? t("planning.panel.hideDone") : t("planning.panel.showDone", { count: done.length })}
					</Button>
					{showDone ? <Cards ideas={done} /> : null}
				</div>
			) : null}
		</div>
	);
}
