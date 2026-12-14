import { useMemo, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Check, X } from "@/components/app-icons";
import { useWorkerFirstRequest, useWorkerPrompts } from "../../../hooks/useWorkflowPanelData";
import type { WorkflowPlan } from "../../../hooks/useWorkflowPlanQuery";
import { formatClockTime } from "../../../lib/format-clock";
import { briefRows, correctionAsker, hasBriefRows, originKey, parseCorrectionList, splitInstructions, stripCodeTicks, type BriefRows, type DeliveredPrompt, type InstructionSet } from "../../../lib/workflow-panel-model";
import { cn } from "../../../lib/utils";
import { ChatMarkdown } from "../../chat/ChatMarkdown";
import { CopyButton } from "./CopyButton";
import { PanelDisclosure } from "./PanelDisclosure";
import { PanelEmpty } from "./PanelEmpty";
import { PanelSection } from "./PanelSection";
import { useQueuedEntry } from "./QueuedWorkerSection";

type PlanNode = WorkflowPlan["nodes"][number];

/** «O Orquestador → Worker · hora». When the daemon does not know who sent it, the line says only «Instrucciones»: nobody is claimed. */
function SenderLine({ origin, createdAt }: { origin: string; createdAt?: string }) {
	const { t } = useTranslation();
	const key = originKey(origin);
	const label = key ? t(key) : t("workflow.history.type.prompt");
	const time = createdAt ? formatClockTime(createdAt) : "";
	const role = t("workflow.role.worker");
	return (
		<div className="mb-3 flex items-center gap-2 text-control" data-testid="sender-line">
			{key ? (
				<span aria-hidden="true" className="grid size-[18px] flex-none place-items-center rounded-full bg-(--sb-chip) text-[10px] font-medium">
					{label.charAt(0).toUpperCase()}
				</span>
			) : null}
			<b className="font-medium">{label}</b>
			<span className="text-muted-foreground">{time ? t("workflow.instructions.toWorkerAt", { role, time }) : t("workflow.instructions.toWorker", { role })}</span>
		</div>
	);
}

const rowClass = "flex flex-col gap-1.5 border-t border-(--sb-chip) py-3 text-sm";
const labelClass = "text-xs font-medium text-muted-foreground";

function Row({ label, children }: { label: string; children: ReactNode }) {
	return (
		<div className={rowClass} data-testid="brief-row">
			<span className={labelClass}>{label}</span>
			{children}
		</div>
	);
}

function Items({ items, marker, mono = false }: { items: string[]; marker: "ok" | "no" | "dot"; mono?: boolean }) {
	return (
		<ul className="m-0 flex list-none flex-col gap-1.5 p-0">
			{items.map((item, index) => (
				<li className="flex items-start gap-2" key={`${index}:${item}`}>
					{marker === "ok" ? <Check aria-hidden="true" className="mt-[3px] size-icon-sm flex-none text-(--sb-green)" /> : null}
					{marker === "no" ? <X aria-hidden="true" className="mt-[3px] size-icon-sm flex-none text-(--sb-coral)" /> : null}
					{marker === "dot" ? <span aria-hidden="true" className="mt-2 size-[5px] flex-none rounded-full bg-muted-foreground" /> : null}
					<span className={cn("min-w-0 [overflow-wrap:anywhere]", mono && "font-mono text-[13px]")}>{mono ? stripCodeTicks(item) : item}</span>
				</li>
			))}
		</ul>
	);
}

/** The brief by sections: only the rows the orchestrator filled in, in the mockup's order. */
function BriefSections({ rows }: { rows: BriefRows }) {
	const { t } = useTranslation();
	return (
		<>
			{rows.goal ? <Row label={t("workflow.instructions.goal")}><p className="m-0 [overflow-wrap:anywhere]">{rows.goal}</p></Row> : null}
			{rows.context ? <Row label={t("workflow.instructions.context")}><p className="m-0 [overflow-wrap:anywhere]">{rows.context}</p></Row> : null}
			{rows.mayTouch.length > 0 ? <Row label={t("workflow.instructions.mayTouch")}><Items items={rows.mayTouch} marker="ok" mono /></Row> : null}
			{rows.mustNotTouch.length > 0 ? <Row label={t("workflow.instructions.mustNotTouch")}><Items items={rows.mustNotTouch} marker="no" /></Row> : null}
			{rows.criteria.length > 0 ? <Row label={t("workflow.instructions.criteria")}><Items items={rows.criteria} marker="dot" /></Row> : null}
			{rows.delivery.length > 0 ? <Row label={t("workflow.instructions.delivery")}><Items items={rows.delivery} marker="dot" /></Row> : null}
		</>
	);
}

/** The exact text, labelled by part, with one button that copies it all. */
function ExactText({ set }: { set: InstructionSet }) {
	const { t } = useTranslation();
	const parts = [...set.system.map((prompt) => ({ prompt, label: t("workflow.instructions.part.system") })), ...(set.initial ? [{ prompt: set.initial, label: t("workflow.instructions.part.task") }] : [])];
	if (parts.length === 0) return null;
	return (
		<PanelDisclosure summary={t("workflow.instructions.exact")}>
			<div className="mt-1.5 flex flex-col gap-2.5" data-testid="exact-text">
				{parts.map(({ prompt, label }) => (
					<div key={prompt.id}>
						<p className="mb-1 text-xs font-medium text-muted-foreground">{label}</p>
						<div className="relative">
							<pre className="scrollbar-none max-h-72 overflow-y-auto whitespace-pre-wrap rounded-[10px] bg-(--sb-lane) py-3 pr-10 pl-3 font-mono text-[12.5px] leading-relaxed [overflow-wrap:anywhere]">{prompt.text}</pre>
							<div className="absolute top-1.5 right-1.5">
								<CopyButton className="size-7 rounded-[8px] bg-(--sb-chip)" label={t("workflow.instructions.copy")} text={prompt.text} />
							</div>
						</div>
					</div>
				))}
			</div>
		</PanelDisclosure>
	);
}

/** One correction: who asked, the numbered items when the text is a list, otherwise the text as markdown. */
function Correction({ prompt }: { prompt: DeliveredPrompt }) {
	const { t } = useTranslation();
	const asker = correctionAsker(prompt);
	const list = parseCorrectionList(prompt.text);
	return (
		<PanelSection className="bg-[color-mix(in_srgb,var(--sb-coral)_7%,var(--sb-card))]" data-testid="correction">
			<SenderLine createdAt={prompt.createdAt} origin={prompt.origin} />
			{asker ? <p className="mb-2 text-control text-muted-foreground">{t("workflow.instructions.correctionsBy", { origin: t(asker.key, { round: asker.round }) })}</p> : null}
			{list ? (
				<>
					{list.intro ? <ChatMarkdown className="mb-2 text-sm" safeOrigin text={list.intro} /> : null}
					<ol className="m-0 flex flex-col gap-1.5 pl-5 text-sm">
						{list.items.map((item, index) => (
							<li className="[overflow-wrap:anywhere]" key={`${index}:${item}`}>{item}</li>
						))}
					</ol>
					{list.closing ? <p className="mt-2 mb-0 text-control text-muted-foreground">{list.closing}</p> : null}
				</>
			) : (
				<ChatMarkdown className="text-sm" safeOrigin text={prompt.text} />
			)}
		</PanelSection>
	);
}

/**
 * Instrucciones: what the worker was told. The brief comes by sections from the orchestrator's plan
 * (goal, context, what it may and must not touch, criteria, delivery); each row shows only when the
 * orchestrator wrote it. Without any section, the text Delegient delivered is shown as read-only
 * markdown and says so. Corrections come from the delivered prompts, with who caused each.
 */
export function WorkerInstructionsTab({ node, projectId }: { node: PlanNode; projectId?: string }) {
	const { t } = useTranslation();
	const sessionId = node.workerSessionId;
	const prompts = useWorkerPrompts(sessionId, true);
	const recorded = prompts.isSuccess && prompts.data.length > 0;
	const request = useWorkerFirstRequest(sessionId, prompts.isSuccess && !recorded);
	const set = useMemo<InstructionSet>(() => {
		if (recorded) return splitInstructions(prompts.data);
		const first = request.data;
		const initial: DeliveredPrompt | null = first ? { createdAt: first.at, id: 0, origin: "", role: "task", text: first.text } : null;
		return { system: [], initial, corrections: [] };
	}, [recorded, prompts.data, request.data]);
	const rows = useMemo(() => briefRows(node.brief), [node.brief]);
	const sectioned = hasBriefRows(rows);
	const queued = useQueuedEntry(projectId, node);

	const title = t("workflow.tab.instructions");
	if (!sessionId && queued?.promptPreview) {
		// A queued worker: what the plan asked of it, and the text it receives when it starts.
		const willReceive = t("workflow.instructions.willReceive");
		return (
			<div data-testid="worker-instructions">
				{sectioned ? <PanelSection><BriefSections rows={rows} /></PanelSection> : null}
				<PanelSection aria-label={willReceive} title={willReceive}>
					<ChatMarkdown className="text-sm" safeOrigin text={queued.promptPreview} />
				</PanelSection>
			</div>
		);
	}
	if (!sessionId) return <PanelSection title={title}><PanelEmpty>{t("workflow.instructions.notStarted")}</PanelEmpty></PanelSection>;
	if (prompts.isPending || (prompts.isSuccess && !recorded && request.isPending)) return <PanelSection title={title}><PanelEmpty>{t("workflow.instructions.loading")}</PanelEmpty></PanelSection>;
	if (prompts.isError) return <PanelSection title={title}><PanelEmpty>{t("workflow.instructions.error")}</PanelEmpty></PanelSection>;
	if (!set.initial && set.corrections.length === 0 && !sectioned) return <PanelSection title={title}><PanelEmpty>{t("workflow.instructions.notStarted")}</PanelEmpty></PanelSection>;

	return (
		<div data-testid="worker-instructions">
			{set.initial || sectioned ? (
				<PanelSection>
					<SenderLine createdAt={set.initial?.createdAt} origin={set.initial?.origin ?? "orchestrator"} />
					{sectioned ? (
						<BriefSections rows={rows} />
					) : set.initial ? (
						<div data-testid="instruction-message">
							<ChatMarkdown className="text-sm" safeOrigin text={set.initial.text} />
							<p className="mt-2.5 text-control text-muted-foreground">{t(recorded ? "workflow.instructions.notSections" : "workflow.instructions.fromHistory")}</p>
						</div>
					) : null}
					<ExactText set={set} />
				</PanelSection>
			) : null}
			{set.corrections.map((prompt) => (
				<Correction key={prompt.id} prompt={prompt} />
			))}
		</div>
	);
}
