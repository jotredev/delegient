import { useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { Check, CircleX, ExternalLink, Hourglass } from "@/components/app-icons";
import { useWorkerFirstRequest, useWorkerPrs } from "../../../hooks/useWorkflowPanelData";
import type { WorkflowPlan } from "../../../hooks/useWorkflowPlanQuery";
import { aoBridge } from "../../../lib/bridge";
import type { MessageKey } from "../../../i18n/messages";
import { mapId } from "../../../lib/workflow-graph";
import { integrationGate, orderAmongWorkers, summarizeChecks, type GateCondition, type PrCheck } from "../../../lib/workflow-panel-model";
import { toneClass, workerStateView } from "../../../lib/workflow-presentation";
import { cn } from "../../../lib/utils";
import { useUiStore } from "../../../stores/ui-store";
import { Button } from "../../ui/button";
import { Pressable } from "../../ui/pressable";
import type { WorkflowSelection } from "../WorkflowMapContext";
import { ChecklistRow, type ChecklistState } from "./ChecklistRow";
import { PanelDisclosure } from "./PanelDisclosure";
import { PanelEmpty } from "./PanelEmpty";
import { PanelSection } from "./PanelSection";

type PlanNode = WorkflowPlan["nodes"][number];

const conditionKey: Record<GateCondition["id"], MessageKey> = {
	ci: "workflow.gate.cond.ci",
	review: "workflow.gate.cond.review",
	conflicts: "workflow.gate.cond.conflicts",
	checksRan: "workflow.gate.cond.checksRan",
};

const checkStatusKey: Record<PrCheck["status"], MessageKey> = {
	passed: "workflow.ci.status.passed",
	failed: "workflow.ci.status.failed",
	in_progress: "workflow.ci.status.running",
	queued: "workflow.ci.status.queued",
	skipped: "workflow.ci.status.skipped",
	cancelled: "workflow.ci.status.cancelled",
	unknown: "workflow.ci.status.unknown",
};

const LONG_REQUEST_CHARS = 420;

function useOpenExternal() {
	const { t } = useTranslation();
	const showGlobalToast = useUiStore((state) => state.showGlobalToast);
	return (url: string) => {
		aoBridge.app.openExternal(url).catch((error: unknown) => {
			showGlobalToast(t("workflow.panel.openOnGithub"), error instanceof Error ? error.message : undefined, "error");
		});
	};
}

function ExternalButton({ url, children }: { url: string; children: string }) {
	const open = useOpenExternal();
	return (
		<Button className="gap-1.5" onClick={() => open(url)} size="sm" variant="link">
			<ExternalLink aria-hidden="true" className="size-3.5" />
			{children}
		</Button>
	);
}

function CheckStatusIcon({ status }: { status: PrCheck["status"] }) {
	const className = "mt-0.5 size-3.5 shrink-0";
	if (status === "passed") return <Check aria-hidden="true" className={cn(className, "text-(--sb-green)")} />;
	if (status === "failed") return <CircleX aria-hidden="true" className={cn(className, "text-(--sb-coral)")} />;
	return <Hourglass aria-hidden="true" className={cn(className, "text-muted-foreground")} />;
}

/** The checks the CI ran, one per row: name, outcome in words and a link to GitHub. */
function CheckList({ checks }: { checks: readonly PrCheck[] }) {
	const { t } = useTranslation();
	const open = useOpenExternal();
	return (
		<ul className="flex flex-col">
			{checks.map((check) => (
				<li className="flex items-start gap-2 border-t border-(--sb-chip) py-2 first:border-t-0 first:pt-0" key={check.name}>
					<CheckStatusIcon status={check.status} />
					<span className="min-w-0 flex-1 font-mono text-xs [overflow-wrap:anywhere]">{check.name}</span>
					<span className="shrink-0 text-xs text-muted-foreground">{t(checkStatusKey[check.status])}</span>
					{check.url ? (
						<Pressable
							aria-label={`${t("workflow.panel.openOnGithub")}: ${check.name}`}
							className="shrink-0 rounded-sm text-muted-foreground focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring"
							onClick={() => open(check.url as string)}
						>
							<ExternalLink aria-hidden="true" className="size-3.5" />
						</Pressable>
					) : null}
				</li>
			))}
		</ul>
	);
}

function conditionState(condition: GateCondition): ChecklistState {
	return condition.ok === true ? "ok" : condition.ok === false ? "no" : "wait";
}

/** «Can it be integrated into the issue branch?»: the answer, why, the conditions and what the CI ran. */
function IntegrationGate({ node, checks }: { node: PlanNode; checks: readonly PrCheck[] }) {
	const { t, i18n } = useTranslation();
	const gate = integrationGate(node);
	const integrated = node.state === "integrated";
	const tone = integrated || gate.verdict === "yes" ? "good" : gate.verdict === "noPr" ? undefined : "bad";
	const head = integrated
		? t("workflow.gate.integrated")
		: t(gate.verdict === "yes" ? "workflow.gate.yes" : gate.verdict === "no" ? "workflow.gate.no" : "workflow.gate.notYet");
	const missing = new Intl.ListFormat(i18n.language, { style: "long", type: "conjunction" }).format(gate.missing.map((id) => t(conditionKey[id]).toLowerCase()));
	const why = integrated
		? t("workflow.gate.why.integrated")
		: gate.verdict === "noPr"
			? t("workflow.gate.noPr")
			: gate.verdict === "yes"
				? t("workflow.gate.why.ready")
				: gate.verdict === "no"
					? t("workflow.gate.why.conflicts")
					: t("workflow.gate.why.missing", { missing });
	const { passed, total } = summarizeChecks(checks);
	return (
		<PanelSection data-testid="workflow-gate" title={t("workflow.gate.title.issueBranch")} tone={tone}>
			<p className={cn("mb-1 font-medium", tone === "good" && "text-(--sb-green)", tone === "bad" && "text-(--sb-coral)")} data-gate-head="">
				{head}
			</p>
			<p>{why}</p>
			{gate.conditions.length > 0 ? (
				<ul className="mt-2 flex flex-col gap-1.5">
					{gate.conditions.map((condition) => (
						<ChecklistRow
							detail={condition.id === "ci" && total > 0 ? t("workflow.ci.greenCount", { passed, total }) : undefined}
							key={condition.id}
							state={conditionState(condition)}
						>
							{t(conditionKey[condition.id])}
						</ChecklistRow>
					))}
				</ul>
			) : null}
			{checks.length > 0 ? (
				<PanelDisclosure summary={`${t("workflow.ci.whatTitle")} (${t("workflow.ci.greenCount", { passed, total })})`}>
					<p className="mb-2 text-muted-foreground">{t("workflow.ci.whatBody")}</p>
					<CheckList checks={checks} />
				</PanelDisclosure>
			) : gate.verdict === "noPr" ? (
				<p className="mt-2 text-control text-muted-foreground">{t("workflow.ci.none")}</p>
			) : null}
		</PanelSection>
	);
}

/** The worker conversation's first message, clamped with a toggle when it is long. */
function RequestText({ text }: { text: string }) {
	const { t } = useTranslation();
	const [expanded, setExpanded] = useState(false);
	const long = text.length > LONG_REQUEST_CHARS;
	return (
		<div>
			<p className={cn("whitespace-pre-wrap [overflow-wrap:anywhere]", long && !expanded && "line-clamp-6")} data-testid="workflow-request">
				{text}
			</p>
			{long ? (
				<Pressable
					aria-expanded={expanded}
					className="mt-1 rounded-sm text-control font-medium text-muted-foreground focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring"
					onClick={() => setExpanded((value) => !value)}
				>
					{t(expanded ? "workflow.summary.showLess" : "workflow.summary.showAll")}
				</Pressable>
			) : null}
		</div>
	);
}

function OrderChip({ node, onOpen }: { node: PlanNode; onOpen: () => void }) {
	const { t } = useTranslation();
	const view = workerStateView(node.state);
	const integrated = node.state === "integrated";
	return (
		<Pressable
			aria-label={`${t("workflow.summary.openWorker", { number: node.subIssue.number })}, ${t(view.labelKey)}`}
			className={cn(
				"inline-flex items-center gap-1 whitespace-nowrap rounded-full bg-[color-mix(in_srgb,var(--wf-tone)_13%,transparent)] py-0.5 pl-1.5 pr-2 text-[11.5px] text-(--wf-tone) focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring",
				toneClass(view.tone),
			)}
			data-order-chip={node.id}
			onClick={onOpen}
		>
			{integrated ? <Check aria-hidden="true" className="size-[11px]" /> : <span aria-hidden="true" className="size-1.5 rounded-full bg-current" />}
			<b className="font-medium">#{node.subIssue.number}</b> {t(view.labelKey).toLowerCase()}
		</Pressable>
	);
}

function OrderGroup({ label, nodes, onSelect }: { label: string; nodes: PlanNode[]; onSelect: (selection: WorkflowSelection) => void }) {
	if (nodes.length === 0) return null;
	return (
		<div className="flex flex-wrap items-center gap-1.5">
			<span className="text-muted-foreground">{label}</span>
			{nodes.map((node) => (
				<OrderChip key={node.id} node={node} onOpen={() => onSelect({ nodeId: mapId.worker(node.id) })} />
			))}
		</div>
	);
}

/** Resumen: can it be integrated, what it was asked, what it must meet, and its order among the workers. */
export function WorkerSummaryTab({ plan, node, onSelect }: { plan: WorkflowPlan; node: PlanNode; onSelect: (selection: WorkflowSelection) => void }) {
	const { t } = useTranslation();
	const sessionId = node.workerSessionId;
	const prs = useWorkerPrs(node.pr ? sessionId : null, true);
	const request = useWorkerFirstRequest(sessionId, true);
	const order = useMemo(() => orderAmongWorkers(plan, node), [plan, node]);
	const pr = prs.data?.find((candidate) => candidate.number === node.pr?.number) ?? prs.data?.[0];
	const checks = pr?.ci.checks ?? [];
	const independent = order.waitedFor.length + order.waitsFor.length + order.unblocks.length === 0;
	return (
		<div data-testid="worker-summary">
			<IntegrationGate checks={checks} node={node} />
			<PanelSection title={t(request.data ? "workflow.summary.askedOf" : "workflow.summary.willDo")}>
				{request.data ? (
					<RequestText text={request.data.text} />
				) : (
					<PanelEmpty>{t("workflow.summary.willDoEmpty")}</PanelEmpty>
				)}
				{node.subIssue.url ? (
					<div className="mt-1.5">
						<ExternalButton url={node.subIssue.url}>{t("workflow.summary.openSubIssue")}</ExternalButton>
					</div>
				) : null}
			</PanelSection>
			<PanelSection title={t("workflow.summary.mustMeet")}>
				<PanelEmpty>{t("workflow.summary.mustMeetEmpty")}</PanelEmpty>
			</PanelSection>
			<PanelSection title={t("workflow.summary.order")}>
				{independent ? (
					<p>{t("workflow.summary.independent")}</p>
				) : (
					<div className="flex flex-col gap-2">
						<OrderGroup label={t("workflow.summary.waitedFor")} nodes={order.waitedFor} onSelect={onSelect} />
						<OrderGroup label={t("workflow.summary.waitsFor")} nodes={order.waitsFor} onSelect={onSelect} />
						<OrderGroup label={t("workflow.summary.unblocks")} nodes={order.unblocks} onSelect={onSelect} />
					</div>
				)}
			</PanelSection>
		</div>
	);
}
