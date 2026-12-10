import { useMemo } from "react";
import { useTranslation } from "react-i18next";
import { useWorkerFirstRequest, useWorkerPrompts } from "../../../hooks/useWorkflowPanelData";
import type { WorkflowPlan } from "../../../hooks/useWorkflowPlanQuery";
import { formatClockTime } from "../../../lib/format-clock";
import { exactInstructionText, originKey, splitInstructions, type DeliveredPrompt, type InstructionSet } from "../../../lib/workflow-panel-model";
import { ChatMarkdown } from "../../chat/ChatMarkdown";
import { CopyButton } from "./CopyButton";
import { PanelDisclosure } from "./PanelDisclosure";
import { PanelEmpty } from "./PanelEmpty";
import { PanelSection } from "./PanelSection";

type PlanNode = WorkflowPlan["nodes"][number];

/** «Origen → Worker · hora». When the daemon does not know who sent it, the line says only «Instrucciones»: nobody is claimed. */
function SenderLine({ prompt }: { prompt: DeliveredPrompt }) {
	const { t } = useTranslation();
	const key = originKey(prompt.origin);
	return (
		<p className="mb-2 text-xs text-muted-foreground">
			{t("workflow.instructions.sender", {
				origin: key ? t(key) : t("workflow.history.type.prompt"),
				role: t("workflow.role.worker"),
				time: formatClockTime(prompt.createdAt),
			})}
		</p>
	);
}

/** One delivered message, rendered as read-only markdown. */
function Message({ prompt }: { prompt: DeliveredPrompt }) {
	return (
		<div data-testid="instruction-message">
			<SenderLine prompt={prompt} />
			<ChatMarkdown className="text-sm" safeOrigin text={prompt.text} />
		</div>
	);
}

/** The exact text, labelled by part, with one button that copies it all. */
function ExactText({ set }: { set: InstructionSet }) {
	const { t } = useTranslation();
	const parts = [...set.system.map((prompt) => ({ prompt, label: t("workflow.instructions.part.system") })), ...(set.initial ? [{ prompt: set.initial, label: t("workflow.instructions.part.task") }] : [])];
	return (
		<PanelDisclosure summary={t("workflow.instructions.exact")}>
			<div className="flex items-start gap-2">
				<p className="min-w-0 flex-1 text-muted-foreground">{t("workflow.instructions.exactHint")}</p>
				<CopyButton label={t("workflow.instructions.copy")} text={exactInstructionText(set)} />
			</div>
			<div className="mt-1.5 flex flex-col gap-2.5" data-testid="exact-text">
				{parts.map(({ prompt, label }) => (
					<div key={prompt.id}>
						<p className="mb-1 text-xs font-medium text-muted-foreground">{label}</p>
						<pre className="scrollbar-none max-h-72 overflow-y-auto whitespace-pre-wrap rounded-[10px] bg-(--sb-lane) px-3 py-2.5 font-mono text-xs leading-relaxed [overflow-wrap:anywhere]">{prompt.text}</pre>
					</div>
				))}
			</div>
		</PanelDisclosure>
	);
}

/**
 * Instrucciones: what the worker was told. The text comes from the prompts Delegient delivered to its
 * agent (standing rules, the task, later corrections with who caused each). A session from before
 * those were recorded falls back to its first message and says so. The text is never parsed into fields.
 */
export function WorkerInstructionsTab({ node }: { node: PlanNode }) {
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

	const title = t("workflow.tab.instructions");
	if (!sessionId) return <PanelSection title={title}><PanelEmpty>{t("workflow.instructions.notStarted")}</PanelEmpty></PanelSection>;
	if (prompts.isPending || (prompts.isSuccess && !recorded && request.isPending)) return <PanelSection title={title}><PanelEmpty>{t("workflow.instructions.loading")}</PanelEmpty></PanelSection>;
	if (prompts.isError) return <PanelSection title={title}><PanelEmpty>{t("workflow.instructions.error")}</PanelEmpty></PanelSection>;
	if (!set.initial && set.corrections.length === 0) return <PanelSection title={title}><PanelEmpty>{t("workflow.instructions.notStarted")}</PanelEmpty></PanelSection>;

	return (
		<div data-testid="worker-instructions">
			{set.initial ? (
				<PanelSection title={t("workflow.instructions.first")}>
					<Message prompt={set.initial} />
					<p className="mt-2.5 text-control text-muted-foreground">{t(recorded ? "workflow.instructions.notStoredCard" : "workflow.instructions.fromHistory")}</p>
					<ExactText set={set} />
				</PanelSection>
			) : null}
			{set.corrections.length > 0 ? (
				<PanelSection title={t("workflow.instructions.followUps")}>
					<div className="flex flex-col divide-y divide-(--sb-chip)">
						{set.corrections.map((prompt) => (
							<div className="py-2.5 first:pt-0 last:pb-0" key={prompt.id}>
								<Message prompt={prompt} />
							</div>
						))}
					</div>
				</PanelSection>
			) : null}
		</div>
	);
}
