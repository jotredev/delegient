import { useEffect, useMemo, useRef } from "react";
import { useTranslation } from "react-i18next";
import { useWorkerFirstRequest, useWorkerPrompts } from "../../../hooks/useWorkflowPanelData";
import type { WorkflowPlan } from "../../../hooks/useWorkflowPlanQuery";
import { formatClockTime } from "../../../lib/format-clock";
import { originKey, type DeliveredPrompt } from "../../../lib/workflow-panel-model";
import { ChatMarkdown } from "../../chat/ChatMarkdown";
import { CopyButton } from "./CopyButton";
import { PanelDisclosure } from "./PanelDisclosure";
import { PanelEmpty } from "./PanelEmpty";
import { PanelSection } from "./PanelSection";

const byDelivery = (a: DeliveredPrompt, b: DeliveredPrompt) => Date.parse(a.createdAt) - Date.parse(b.createdAt) || a.id - b.id;
const fromPerson = (prompt: DeliveredPrompt) => prompt.origin === "person" || prompt.origin === "";

/** «Tú → Orquestador · hora · mensaje posterior»: who wrote it, to whom, when. Nobody is named when the daemon does not know. */
function MessageHead({ origin, createdAt, later }: { origin: string; createdAt: string; later: boolean }) {
	const { t } = useTranslation();
	const key = originKey(origin);
	const label = key ? t(key) : t("workflow.history.type.prompt");
	const time = createdAt ? formatClockTime(createdAt) : "";
	return (
		<div className="mb-1.5 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-control" data-testid="message-head">
			{key ? (
				<span aria-hidden="true" className="grid size-[18px] flex-none place-items-center rounded-full bg-(--sb-chip) text-[10px] font-medium">
					{label.charAt(0).toUpperCase()}
				</span>
			) : null}
			<b className="font-medium">{label}</b>
			<span className="text-muted-foreground">
				{t("workflow.instructions.toWorkerAt", { role: t("workflow.role.orchestrator"), time })}
				{later ? ` · ${t("workflow.issue.request.later")}` : ""}
			</span>
		</div>
	);
}

function Message({ prompt, later }: { prompt: Pick<DeliveredPrompt, "origin" | "createdAt" | "text">; later: boolean }) {
	return (
		<div className="border-t border-(--sb-chip) pt-3 first:border-t-0 first:pt-0 [&:not(:first-child)]:mt-3" data-testid="issue-message">
			<MessageHead createdAt={prompt.createdAt} later={later} origin={prompt.origin} />
			<ChatMarkdown className="text-sm" safeOrigin text={prompt.text} />
		</div>
	);
}

/** A block of delivered text, scrollable inside its own height, with a copy button. */
function TextBlock({ text, label }: { text: string; label?: string }) {
	const { t } = useTranslation();
	return (
		<div className="mt-2">
			{label ? <p className="mb-1 text-xs font-medium text-muted-foreground">{label}</p> : null}
			<div className="relative">
				<pre className="scrollbar-none max-h-72 overflow-y-auto whitespace-pre-wrap rounded-[10px] bg-(--sb-lane) py-3 pr-10 pl-3 font-mono text-[12.5px] leading-relaxed [overflow-wrap:anywhere]" data-testid="issue-text-block">{text}</pre>
				<div className="absolute top-1.5 right-1.5">
					<CopyButton className="size-7 rounded-[8px] bg-(--sb-chip)" label={t("workflow.instructions.copy")} text={text} />
				</div>
			</div>
		</div>
	);
}

/**
 * Instrucciones of the issue: what the person asked the orchestrator (the first message and any later one, with
 * time), what Delegient added before sending it and the exact text, in delivery order. When the daemon kept no copy
 * of what it delivered, only the person's first message is shown and the rest says it is not stored.
 */
export function IssueInstructionsTab({ plan, focusRequest, focusKey, onFocused }: { plan: WorkflowPlan; focusRequest: boolean; /** Changes every time the request is asked for again, so the heading takes focus again. */ focusKey?: unknown; onFocused?: () => void }) {
	const { t } = useTranslation();
	const sessionId = plan.orchestratorSessionId;
	const prompts = useWorkerPrompts(sessionId, true);
	const recorded = prompts.isSuccess && prompts.data.length > 0;
	const first = useWorkerFirstRequest(sessionId, prompts.isSuccess && !recorded);
	const headingRef = useRef<HTMLSpanElement>(null);
	useEffect(() => {
		if (!focusRequest) return;
		headingRef.current?.focus();
		onFocused?.();
		// eslint-disable-next-line react-hooks/exhaustive-deps
	}, [focusRequest, focusKey]);

	const sorted = useMemo(() => [...(prompts.data ?? [])].sort(byDelivery), [prompts.data]);
	const system = sorted.filter((prompt) => prompt.role === "system");
	const rest = sorted.filter((prompt) => prompt.role !== "system");
	const asked = rest.filter(fromPerson);
	const others = rest.filter((prompt) => !fromPerson(prompt));
	const exact = sorted.map((prompt) => prompt.text).join("\n\n");
	const loading = prompts.isPending || (prompts.isSuccess && !recorded && first.isPending);

	return (
		<div data-testid="issue-instructions">
			<PanelSection
				title={
					<span className="rounded-sm focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring" data-testid="issue-request-heading" ref={headingRef} tabIndex={-1}>
						{t("workflow.issue.request.title")}
					</span>
				}
			>
				{loading ? (
					<PanelEmpty>{t("workflow.instructions.loading")}</PanelEmpty>
				) : prompts.isError ? (
					<PanelEmpty>{t("workflow.instructions.error")}</PanelEmpty>
				) : recorded && asked.length > 0 ? (
					asked.map((prompt, index) => <Message key={prompt.id} later={index > 0} prompt={prompt} />)
				) : !recorded && first.data ? (
					<>
						<Message later={false} prompt={{ createdAt: first.data.at, origin: "", text: first.data.text }} />
						<p className="mt-2.5 text-control text-muted-foreground">{t("workflow.instructions.fromHistory")}</p>
					</>
				) : (
					<PanelEmpty>{t("workflow.issue.request.empty")}</PanelEmpty>
				)}
			</PanelSection>
			{others.length > 0 ? (
				<PanelSection title={t("workflow.issue.request.others")}>
					{others.map((prompt) => (
						<Message key={prompt.id} later prompt={prompt} />
					))}
				</PanelSection>
			) : null}
			<PanelSection title={t("workflow.issue.added.title")}>
				{system.length > 0 ? (
					<>
						<p className="text-muted-foreground">{t("workflow.issue.added.stored")}</p>
						{system.map((prompt) => (
							<TextBlock key={prompt.id} text={prompt.text} />
						))}
					</>
				) : (
					<PanelEmpty>{t("workflow.issue.added.body")}</PanelEmpty>
				)}
			</PanelSection>
			{recorded ? (
				<PanelSection>
					<PanelDisclosure className="mt-0" summary={t("workflow.instructions.exact")}>
						<p className="mb-1 text-control text-muted-foreground">{t("workflow.issue.exact.hint")}</p>
						<TextBlock text={exact} />
					</PanelDisclosure>
				</PanelSection>
			) : null}
		</div>
	);
}
