import { agentLabel } from "@aoagents/product-ui";
import { useTranslation } from "react-i18next";
import type { AgentSpec } from "../../lib/workflow-agent";
import { AgentAvatar } from "../AgentAvatar";
import { formatEffortLabel } from "../settings/EffortPicker";
import { Tooltip, TooltipContent, TooltipTrigger } from "../ui/tooltip";
import { useWorkflowMap } from "./WorkflowMapContext";
import { LetterAvatar } from "./WorkflowNodeShell";

/**
 * Card footer: who runs this step. Line 1 is the logo with «role · agent»; line 2 is the model
 * (mono) and the reasoning, muted. Each line stays on one row with an ellipsis, and the tooltip
 * carries the full text. Anything not known yet is left out, and line 2 with it.
 */
export function WorkflowAgentFooter({ id, role, spec, letter }: { id: string; role: string; spec: AgentSpec; letter: string }) {
	const { t } = useTranslation();
	const { select } = useWorkflowMap();
	const agent = spec.agent ? agentLabel(spec.agent) : "";
	const effort = spec.effort ? t("workflow.footer.reasoning", { level: formatEffortLabel(spec.effort, t).toLowerCase() }) : "";
	const full = [role, agent, spec.model, effort].filter(Boolean).join(" · ");
	const hasSecondLine = Boolean(spec.model || effort);
	return (
		<Tooltip>
			<TooltipTrigger asChild>
				{/* The footer sits over the card's overlay button, so a click here opens the card too. */}
				<div
					className="pointer-events-auto relative z-10 flex min-w-0 flex-1 cursor-pointer flex-col gap-0.5"
					data-workflow-footer=""
					onClick={() => select({ nodeId: id })}
				>
					<div className="flex min-w-0 items-center gap-2">
						{spec.agent ? <AgentAvatar className="size-[18px]" decorative provider={spec.agent} /> : <LetterAvatar letter={letter} />}
						<span className="min-w-0 flex-1 truncate" data-workflow-footer-agent="">
							<span className="font-medium text-foreground">{role}</span>
							{agent ? ` · ${agent}` : null}
						</span>
					</div>
					{hasSecondLine ? (
						<div className="min-w-0 truncate pl-[26px] text-[11px]" data-workflow-footer-model="">
							{spec.model ? <span className="font-mono">{spec.model}</span> : null}
							{spec.model && effort ? " · " : null}
							{effort}
						</div>
					) : null}
				</div>
			</TooltipTrigger>
			<TooltipContent>{full}</TooltipContent>
		</Tooltip>
	);
}
