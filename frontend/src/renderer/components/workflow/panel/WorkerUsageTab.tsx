import { useMemo } from "react";
import { useTranslation } from "react-i18next";
import { formatTokens, formatUsd } from "../../../lib/usage-format";
import type { WorkflowPlan } from "../../../hooks/useWorkflowPlanQuery";
import { ChartSlot } from "../../charts/ChartSlot";
import { LazyStackedBarChart } from "../../charts/LazyCharts";
import { PanelEmpty } from "./PanelEmpty";
import { PanelSection } from "./PanelSection";

type PlanNode = WorkflowPlan["nodes"][number];

const BAR_HEIGHT = 8;
const formatShare = (fraction: number) => `${Math.round(fraction * 100)} %`;

/**
 * Consumo: what the worker has cost and how its tokens split. It reads `node.usage` and makes no request. The cost
 * comes with how it is known (the agent reported it, or Delegient computed it from the tokens); the tokens as a list
 * and as one bar, plus how much of the input came from the cache. There is no turns, duration or model line: the
 * daemon does not report them.
 */
export function WorkerUsageTab({ node }: { node: PlanNode }) {
	const { t, i18n } = useTranslation();
	const usage = node.usage;
	const locale = i18n.language;
	const formatValue = useMemo(() => (value: number) => formatTokens(value, locale), [locale]);
	const parts = useMemo(
		() => [
			{ color: "var(--color-status-ready)", id: "cacheRead", label: t("workflow.usage.cacheRead"), value: usage.cacheReadTokens },
			{ color: "var(--color-status-merged)", id: "cacheWrite", label: t("workflow.usage.cacheWrite"), value: usage.cacheWriteTokens },
			{ color: "var(--color-status-working)", id: "uncached", label: t("workflow.usage.uncached"), value: usage.uncachedInputTokens },
		],
		[usage.cacheReadTokens, usage.cacheWriteTokens, usage.uncachedInputTokens, t],
	);
	if (!usage.available) {
		return (
			<PanelSection data-testid="worker-usage" title={t("workflow.tab.usage")}>
				<PanelEmpty>{t("workflow.usage.unavailable")}</PanelEmpty>
			</PanelSection>
		);
	}
	const input = usage.uncachedInputTokens + usage.cacheReadTokens + usage.cacheWriteTokens;
	const cachePercent = Math.round(usage.cacheHitRatio * 100);
	const rows: [string, number][] = [
		[t("workflow.usage.uncached"), usage.uncachedInputTokens],
		[t("workflow.usage.cacheRead"), usage.cacheReadTokens],
		[t("workflow.usage.cacheWrite"), usage.cacheWriteTokens],
		[t("workflow.usage.output"), usage.outputTokens],
	];
	return (
		<div data-testid="worker-usage">
			{usage.costKind !== "none" ? (
				<PanelSection title={t("workflow.usage.cost")}>
					<div className="text-[26px] font-medium leading-tight tabular-nums" data-testid="usage-cost">{formatUsd(usage.costNanos, locale)}</div>
					<p className="mt-1 text-control text-muted-foreground" data-testid="usage-cost-kind">{t(usage.costKind === "reported" ? "workflow.usage.kind.reported" : "workflow.usage.kind.calculated")}</p>
				</PanelSection>
			) : null}
			<PanelSection title={t("workflow.usage.tokens")}>
				<dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-3 gap-y-1.5 text-sm text-muted-foreground">
					{rows.map(([label, value]) => (
						<div className="contents" key={label}>
							<dt>{label}</dt>
							<dd className="text-right font-medium tabular-nums text-foreground" data-testid="usage-token">{formatTokens(value, locale)}</dd>
						</div>
					))}
				</dl>
				{input > 0 ? (
					<>
						<div className="mb-1.5 mt-3">
							<ChartSlot errorLabel="" height={BAR_HEIGHT} loadingLabel="">
								<LazyStackedBarChart ariaLabel={t("workflow.usage.barLabel")} formatPercent={formatShare} formatValue={formatValue} height={BAR_HEIGHT} parts={parts} />
							</ChartSlot>
						</div>
						<p className="text-control text-muted-foreground" data-testid="usage-cache">{t("workflow.usage.cacheShare", { percent: cachePercent, rest: 100 - cachePercent })}</p>
					</>
				) : null}
			</PanelSection>
		</div>
	);
}
