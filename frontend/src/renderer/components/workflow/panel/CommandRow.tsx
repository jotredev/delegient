import { useTranslation } from "react-i18next";
import type { MessageKey } from "../../../i18n/messages";
import { formatClockTime, formatDurationMs } from "../../../lib/format-clock";
import { describeCommand, type CommandState, type ToolCall } from "../../../lib/workflow-panel-model";
import type { StateView } from "../../../lib/workflow-presentation";
import { WorkflowStatusPill } from "../WorkflowStatusPill";
import { CopyButton } from "./CopyButton";
import { PanelDisclosure } from "./PanelDisclosure";

const stateView: Record<CommandState, Pick<StateView, "tone" | "glyph">> = {
	ok: { tone: "ready", glyph: "check" },
	failed: { tone: "failure", glyph: "alert" },
	running: { tone: "working", glyph: "spinner" },
	server: { tone: "validating", glyph: "dot" },
	unknown: { tone: "idle", glyph: "wait" },
};

const categoryKeys: Record<string, MessageKey> = {
	test: "workflow.activity.cmd.category.test",
	build: "workflow.activity.cmd.category.build",
	lint: "workflow.activity.cmd.category.lint",
	typecheck: "workflow.activity.cmd.category.typecheck",
	install: "workflow.activity.cmd.category.install",
	git: "workflow.activity.cmd.category.git",
	github: "workflow.activity.cmd.category.github",
	search: "workflow.activity.cmd.category.search",
	read: "workflow.activity.cmd.category.read",
};

/**
 * One command the agent ran: when, how long, its category and outcome (icon and words), what it does
 * in plain words only when the agent said so or the command is a known family, the command itself
 * with a copy button, and its output behind a disclosure.
 */
export function CommandRow({ call, state }: { call: ToolCall; state: CommandState }) {
	const { t } = useTranslation();
	const known = call.summary ? null : describeCommand(call.command);
	const what = call.summary || (known ? t(known.key, known.values) : "");
	const category = categoryKeys[call.category ?? ""];
	// The exit code only when the agent reported one.
	const label =
		state === "running" ? t("workflow.activity.cmd.running")
		: state === "server" ? t("workflow.activity.cmd.server")
		: state === "unknown" ? t("workflow.activity.cmd.noResult")
		: state === "ok" ? (call.exitCode === null ? t("workflow.activity.cmd.okNoCode") : t("workflow.activity.cmd.ok", { code: call.exitCode }))
		: call.exitCode === null ? t("workflow.activity.cmd.failedNoCode") : t("workflow.activity.cmd.failed", { code: call.exitCode });
	return (
		<article className="border-t border-(--sb-chip) py-3 text-control first:border-t-0 first:pt-0 last:pb-0" data-command-state={state} data-testid="command-row">
			<div className="mb-1.5 flex flex-wrap items-center gap-x-2 gap-y-1">
				<time className="text-xs tabular-nums text-muted-foreground" dateTime={call.startedAt}>{formatClockTime(call.startedAt)}</time>
				{call.durationMs !== null ? <span className="text-xs tabular-nums text-muted-foreground">{formatDurationMs(call.durationMs)}</span> : null}
				{category ? <span className="rounded-[5px] bg-(--sb-chip) px-1.5 py-px text-[11px] text-muted-foreground">{t(category)}</span> : null}
				<span className="ml-auto"><WorkflowStatusPill label={label} view={stateView[state]} /></span>
			</div>
			{what ? <p className="mb-1.5" data-testid="command-what">{what}</p> : null}
			<div className="flex items-start gap-1.5 rounded-[10px] bg-(--sb-lane) py-1 pl-3 pr-1">
				<code className="min-w-0 flex-1 whitespace-pre-wrap py-1 font-mono text-xs [overflow-wrap:anywhere]"><span aria-hidden="true" className="text-muted-foreground">$ </span>{call.command}</code>
				<CopyButton label={t("workflow.activity.cmd.copy")} text={call.command} />
			</div>
			<PanelDisclosure summary={t("workflow.activity.cmd.showOutput")}>
				{call.output ? (
					<pre className="scrollbar-none max-h-64 overflow-y-auto whitespace-pre-wrap rounded-[10px] bg-(--sb-lane) px-3 py-2.5 font-mono text-xs leading-relaxed [overflow-wrap:anywhere]">{call.output}</pre>
				) : (
					<p className="text-muted-foreground">{t("workflow.activity.cmd.noOutput")}</p>
				)}
				{call.outputTruncated ? <p className="mt-1.5 text-xs text-muted-foreground">{t("workflow.activity.cmd.truncated")}</p> : null}
			</PanelDisclosure>
		</article>
	);
}
