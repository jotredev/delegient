import { agentLabel } from "@aoagents/product-ui";
import { useTranslation } from "react-i18next";
import type { AgentSpec } from "../../lib/workflow-agent";
import { AgentAvatar } from "../AgentAvatar";
import { formatEffortLabel } from "../settings/EffortPicker";
import { Tooltip, TooltipContent, TooltipTrigger } from "../ui/tooltip";
import { useWorkflowMap } from "./WorkflowMapContext";
import { LetterAvatar } from "./WorkflowNodeShell";

/**
 * Card footer: who runs this step. Role, agent, model (mono) and reasoning on one line with
 * an ellipsis; the tooltip carries the full text. Anything not known yet is left out.
 */
export function WorkflowAgentFooter({ id, role, spec, letter }: { id: string; role: string; spec: AgentSpec; letter: string }) {
	const { t } = useTranslation();
	const { select } = useWorkflowMap();
	const agent = spec.agent ? agentLabel(spec.agent) : "";
	const effort = spec.effort ? t("workflow.footer.reasoning", { level: formatEffortLabel(spec.effort, t).toLowerCase() }) : "";
	const full = [role, agent, spec.model, effort].filter(Boolean).join(" · ");
	return (
		<>
			{spec.agent ? <AgentAvatar className="size-[18px]" decorative provider={spec.agent} /> : <LetterAvatar letter={letter} />}
			<Tooltip>
				<TooltipTrigger asChild>
					{/* The footer sits over the card's overlay button, so a click here opens the card too. */}
					<span className="pointer-events-auto relative z-10 min-w-0 flex-1 cursor-pointer truncate" data-workflow-footer="" onClick={() => select({ nodeId: id })}>
						<span className="font-medium text-foreground">{role}</span>
						{agent ? ` · ${agent}` : null}
						{spec.model ? (
							<>
								{" · "}
								<span className="font-mono text-[11px]">{spec.model}</span>
							</>
						) : null}
						{effort ? ` · ${effort}` : null}
					</span>
				</TooltipTrigger>
				<TooltipContent>{full}</TooltipContent>
			</Tooltip>
		</>
	);
}
