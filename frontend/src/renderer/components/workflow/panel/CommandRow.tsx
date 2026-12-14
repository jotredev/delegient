import { useTranslation } from "react-i18next";
import { Check, X } from "@/components/app-icons";
import { formatClockTime, formatDurationMs } from "../../../lib/format-clock";
import { cn } from "../../../lib/utils";
import { describeCommand, type CommandState, type ToolCall } from "../../../lib/workflow-panel-model";
import { CopyButton } from "./CopyButton";
import { PanelDisclosure } from "./PanelDisclosure";

const Spinner = () => <span aria-hidden="true" className="size-3 shrink-0 rounded-full border-2 border-current/30 border-t-current motion-safe:animate-spin" />;

/** How the command stands, in the mockup's plain inline form: icon and words in the state's colour, no pill. */
function Status({ state, serverRunning, call }: { state: CommandState; serverRunning: boolean; call: ToolCall }) {
	const { t } = useTranslation();
	// The exit code only when the agent reported one.
	const label =
		state === "running" ? t("workflow.activity.cmd.running")
		: state === "server" ? t(serverRunning ? "workflow.activity.cmd.serverOn" : "workflow.activity.cmd.server")
		: state === "unknown" ? t("workflow.activity.cmd.noResult")
		: state === "ok" ? (call.exitCode === null ? t("workflow.activity.cmd.okNoCode") : t("workflow.activity.cmd.ok", { code: call.exitCode }))
		: call.exitCode === null ? t("workflow.activity.cmd.failedNoCode") : t("workflow.activity.cmd.failed", { code: call.exitCode });
	const live = state === "running" || (state === "server" && serverRunning);
	return (
		<span
			className={cn(
				"ml-auto inline-flex items-center gap-[5px] whitespace-nowrap text-xs font-medium text-muted-foreground",
				state === "ok" && "text-(--sb-green)",
				state === "failed" && "text-(--sb-coral)",
				live && "text-(--sb-blue)",
			)}
			data-testid="command-status"
		>
			{state === "ok" ? <Check aria-hidden="true" className="size-[13px] shrink-0" /> : null}
			{state === "failed" ? <X aria-hidden="true" className="size-[13px] shrink-0" /> : null}
			{live ? <Spinner /> : null}
			{label}
		</span>
	);
}

/**
 * One command the agent ran, as the mockup's box: when and how long with the outcome (icon and words)
 * on the right, what it does in plain words only when the agent said so or the command is a known
 * family, the command with its copy button inside the block, and the output behind a disclosure.
 */
export function CommandRow({ call, state, serverRunning = false }: { call: ToolCall; state: CommandState; serverRunning?: boolean }) {
	const { t } = useTranslation();
	const known = call.summary ? null : describeCommand(call.command);
	const what = call.summary || (known ? t(known.key, known.values) : "");
	return (
		<article className="rounded-xl bg-(--sb-lane) px-3 py-2.5 text-control" data-command-state={state} data-testid="command-row">
			<div className="mb-1.5 flex items-center gap-2">
				<span className="text-xs tabular-nums text-muted-foreground">
					<time dateTime={call.startedAt}>{formatClockTime(call.startedAt)}</time>
					{call.durationMs !== null ? ` · ${formatDurationMs(call.durationMs)}` : null}
				</span>
				<Status call={call} serverRunning={serverRunning} state={state} />
			</div>
			{what ? <p className="mb-2 text-sm font-medium" data-testid="command-what">{what}</p> : null}
			<div className="flex items-start gap-2 rounded-lg bg-(--frame) py-2 pr-2 pl-2.5">
				<code className="min-w-0 flex-1 font-mono text-[12.5px] leading-normal whitespace-pre-wrap [overflow-wrap:anywhere]"><span aria-hidden="true" className="text-(--sb-green) select-none">$ </span>{call.command}</code>
				<CopyButton className="size-6 rounded-md text-muted-foreground" label={t("workflow.activity.cmd.copy")} text={call.command} />
			</div>
			<PanelDisclosure className="mt-1.5 text-[12.5px]" summary={t("workflow.activity.cmd.showOutput")} triggerClassName="font-normal">
				{call.output ? (
					<pre className="scrollbar-none mt-1.5 max-h-64 overflow-y-auto whitespace-pre-wrap rounded-lg bg-(--frame) px-2.5 py-2 font-mono text-xs leading-[1.55] text-muted-foreground [overflow-wrap:anywhere]">{call.output}</pre>
				) : (
					<p className="mt-1.5 text-muted-foreground">{t("workflow.activity.cmd.noOutput")}</p>
				)}
				{call.outputTruncated ? <p className="mt-1.5 text-xs text-muted-foreground">{t("workflow.activity.cmd.truncated")}</p> : null}
			</PanelDisclosure>
		</article>
	);
}
