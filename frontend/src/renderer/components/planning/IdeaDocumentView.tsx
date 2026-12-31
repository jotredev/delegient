import { useState } from "react";
import { useTranslation } from "react-i18next";
import { apiErrorMessage } from "../../lib/api-client";
import { cn } from "../../lib/utils";
import { formatVersionTime, VersionItem } from "../ArtifactHistory";
import { MarkdownEditor } from "../MarkdownEditor";
import { MarkdownFileView } from "../markdown/MarkdownFileView";
import { Button } from "../ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuTrigger } from "../ui/dropdown-menu";
import { Segmented, SegmentedItem } from "../ui/segmented";
import { DocumentActions } from "./DocumentActions";
import { IdeaLaunchActions } from "./IdeaLaunchActions";
import { IdeaStatusBadge } from "./IdeaStatusBadge";
import { PendingQuestions } from "./PendingQuestions";
import { splitDocument } from "./split-document";
import {
	usePlanningChats,
	usePlanningIdea,
	usePlanningIdeaVersions,
	useUpdatePlanningIdea,
	type PlanningIdeaDetail,
	type PlanningIdeaVersion,
} from "./usePlanning";

/** Unsaved text, kept while the app is open so leaving the document loses nothing. */
type Draft = { text: string; baseVersion: number };
const drafts = new Map<string, Draft>();
export const forgetIdeaDrafts = () => drafts.clear();

export function IdeaDocumentView({ projectId, ideaId }: { projectId: string; ideaId: string }) {
	const { t } = useTranslation();
	const idea = usePlanningIdea(ideaId);
	if (idea.data?.projectId === projectId) return <IdeaDocument key={ideaId} idea={idea.data} />;
	if (idea.isPending) return null;
	return (
		<p role="alert" className="p-6 text-sm text-muted-foreground">
			{idea.error ? apiErrorMessage(idea.error) : t("planning.chat.unavailable")}
		</p>
	);
}

function Markdown({ idea, content }: { idea: PlanningIdeaDetail; content: string }) {
	if (!content.trim()) return null;
	return (
		<MarkdownFileView sessionId={idea.chatSessionId ?? ""} filePath={`${idea.id}.md`} content={content} truncated={false} version={idea.version} />
	);
}

// The pieces read as one document on the planning pane: no page of their own,
// with the headings and bullets of the approved screen.
const DOCUMENT_LOOK =
	"[&_.ao-document-surface]:min-h-0! [&_.ao-document-surface]:bg-transparent! [&_.markdown-body]:bg-transparent! [&_.markdown-body]:py-2! [&_.markdown-body_h1]:text-[1.7rem]! [&_.markdown-body_h2]:text-[1.15rem]! [&_.markdown-body_ul]:list-disc [&_.markdown-body_ol]:list-decimal";

function Reading({ idea }: { idea: PlanningIdeaDetail }) {
	const { before, heading, after } = splitDocument(idea.body, idea.document);
	return (
		<div className={cn("flex flex-col pb-10 pt-6", DOCUMENT_LOOK)}>
			<Markdown idea={idea} content={before} />
			<Markdown idea={idea} content={heading} />
			<div className="mx-auto w-full max-w-[52rem] px-6 py-2">
				<PendingQuestions idea={idea} />
			</div>
			<Markdown idea={idea} content={after} />
		</div>
	);
}

function IdeaDocument({ idea }: { idea: PlanningIdeaDetail }) {
	const { t } = useTranslation();
	const update = useUpdatePlanningIdea(idea.id);
	const chats = usePlanningChats(idea.projectId);
	const versions = usePlanningIdeaVersions(idea.id);
	const [mode, setMode] = useState<"reading" | "markdown">(drafts.has(idea.id) ? "markdown" : "reading");
	const [draft, setDraftState] = useState(() => drafts.get(idea.id));
	const [previewed, setPreviewed] = useState<number>();
	// Remounts the editor when its text is replaced from outside.
	const [editorKey, setEditorKey] = useState(0);
	const preview = versions.data?.find((version) => version.version === previewed);
	const conflict = draft !== undefined && draft.baseVersion !== idea.version;
	const harness = chats.data?.find((chat) => chat.sessionId === idea.chatSessionId)?.harness ?? "claude-code";

	const setDraft = (next: Draft | undefined) => {
		if (next) drafts.set(idea.id, next);
		else drafts.delete(idea.id);
		setDraftState(next);
	};
	const edit = (text: string) => {
		const base = draft?.baseVersion ?? idea.version;
		setDraft(text === idea.body && base === idea.version ? undefined : { text, baseVersion: base });
	};
	const save = (version: number) => {
		if (!draft) return;
		const sent = draft.text;
		update.mutate({ version, body: sent }, {
			onSuccess: (saved) => {
				// Typed on while it was saving: that stays, over the version just written.
				const latest = drafts.get(idea.id);
				setDraft(latest && latest.text !== sent ? { text: latest.text, baseVersion: saved.version } : undefined);
			},
		});
	};
	const discard = () => {
		setDraft(undefined);
		setEditorKey((key) => key + 1);
		update.reset();
	};
	const restore = (version: PlanningIdeaVersion) => {
		update.mutate(
			{ version: idea.version, title: version.title, summary: version.summary, body: version.body },
			{ onSuccess: () => setPreviewed(undefined) },
		);
	};

	return (
		<div className="flex h-full min-h-0 flex-col">
			<header className="flex shrink-0 flex-wrap items-center gap-1.5 px-2 py-2.5">
				<IdeaStatusBadge status={idea.status} />
				<DropdownMenu>
					<DropdownMenuTrigger asChild>
						<Button type="button" variant="quiet" size="sm" className="px-1.5 text-muted-foreground">
							{t("planning.chat.version", { version: idea.version })}
						</Button>
					</DropdownMenuTrigger>
					<DropdownMenuContent align="start" className="max-h-[min(28rem,60vh)] w-72 overflow-y-auto">
						{versions.data?.map((version) => (
							<VersionItem
								key={version.version}
								current={version.version === idea.version}
								fallbackHarness={harness}
								selected={version.version === (previewed ?? idea.version)}
								onSelect={() => setPreviewed(version.version === idea.version ? undefined : version.version)}
								version={{ createdAt: version.createdAt, source: version.author === "user" ? "user" : "agent" }}
							/>
						))}
					</DropdownMenuContent>
				</DropdownMenu>
				<div className="ml-auto flex flex-wrap items-center gap-1.5">
					<Segmented aria-label={t("planning.chat.viewMode")} display="full" className="w-40 shrink-0" value={mode} onValueChange={(value) => { setMode(value as typeof mode); setPreviewed(undefined); }}>
						<SegmentedItem value="reading">{t("planning.chat.reading")}</SegmentedItem>
						<SegmentedItem value="markdown">{t("planning.chat.markdown")}</SegmentedItem>
					</Segmented>
					<DocumentActions ideaId={idea.id} title={(preview ?? idea).title} content={preview ? preview.body : idea.document} />
					<IdeaLaunchActions ideas={[idea]} layout="panel" />
				</div>
			</header>
			{preview ? (
				<div className="flex shrink-0 items-center gap-2 border-y border-border px-4 py-1.5 text-sm">
					<span className="min-w-0 flex-1 truncate text-muted-foreground">{t("artifacts.history.viewing", { time: formatVersionTime(preview.createdAt) })}</span>
					<Button type="button" variant="ghost" size="sm" onClick={() => setPreviewed(undefined)}>{t("artifacts.history.backToCurrent")}</Button>
					<Button type="button" variant="primary" size="sm" disabled={update.isPending} onClick={() => restore(preview)}>{t("artifacts.history.restore")}</Button>
				</div>
			) : null}
			{conflict ? (
				<div role="alert" className="flex shrink-0 flex-wrap items-center gap-2 bg-warning/10 px-4 py-2 text-sm text-foreground">
					<span className="min-w-0 flex-1">{t("planning.chat.agentSaved")}</span>
					<Button type="button" variant="ghost" size="sm" onClick={discard}>{t("planning.chat.dropMine")}</Button>
					<Button type="button" variant="primary" size="sm" disabled={update.isPending} onClick={() => save(idea.version)}>{t("planning.chat.saveMine")}</Button>
				</div>
			) : update.error ? (
				<p role="alert" className="shrink-0 px-4 py-2 text-sm text-destructive">{t("planning.chat.saveFailed")}: {apiErrorMessage(update.error)}</p>
			) : null}
			{draft && !conflict ? (
				<div className="flex shrink-0 justify-end gap-2 px-4 pb-2">
					<Button type="button" variant="ghost" size="sm" onClick={discard}>{t("planning.chat.discard")}</Button>
					<Button type="button" variant="primary" size="sm" disabled={update.isPending} onClick={() => save(draft.baseVersion)}>{t("planning.chat.save")}</Button>
				</div>
			) : null}
			<div className="board-scrollbar min-h-0 flex-1 select-text overflow-y-auto">
				{preview ? (
					<div className={DOCUMENT_LOOK}>
						<Markdown idea={idea} content={preview.body} />
					</div>
				) : mode === "markdown" ? (
					<MarkdownEditor key={editorKey} filePath={`${idea.title}.md`} value={draft?.text ?? idea.body} onChange={edit} />
				) : (
					<Reading idea={idea} />
				)}
			</div>
		</div>
	);
}
