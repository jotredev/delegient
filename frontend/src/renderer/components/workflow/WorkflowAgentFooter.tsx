import { agentLabel } from "@aoagents/product-ui";
import { useTranslation } from "react-i18next";
import type { AgentSpec } from "../../lib/workflow-agent";
import { AgentAvatar } from "../AgentAvatar";
import { formatEffortLabel } from "../settings/EffortPicker";
import { Tooltip, TooltipContent, TooltipTrigger } from "../ui/tooltip";
import { useWorkflowMap } from "./WorkflowMapContext";
import { LetterAvatar } from "./WorkflowNodeShell";

type AgentLineProps = { role: string; spec: AgentSpec; letter: string; showRole?: boolean; showModel?: boolean };

/** The map card's footer: the shared agent line, opening the card's panel on click. */
export function WorkflowAgentFooter({ id, ...line }: AgentLineProps & { id: string }) {
	const { select } = useWorkflowMap();
	return <WorkflowAgentLine {...line} onClick={() => select({ nodeId: id })} />;
}

/**
 * Card footer: who runs this step, on one short line: the logo with «agent · model». The role and
 * the reasoning stay in the tooltip; `showModel={false}` keeps the model there too; `showRole` keeps the role for cards where it is not obvious.
 * Anything not known yet is left out. A long line wraps instead of being cut.
 */
export function WorkflowAgentLine({ role, spec, letter, showRole, showModel = true, onClick }: AgentLineProps & { onClick?: () => void }) {
	const { t } = useTranslation();
	const agent = spec.agent ? agentLabel(spec.agent) : "";
	const effort = spec.effort ? t("workflow.footer.reasoning", { level: formatEffortLabel(spec.effort, t).toLowerCase() }) : "";
	const full = [role, agent, spec.model, effort].filter(Boolean).join(" · ");
	const model = showModel ? spec.model : "";
	const lead = [showRole ? role : "", agent].filter(Boolean).join(" · ") || (model ? "" : role);
	return (
		<Tooltip>
			<TooltipTrigger asChild>
				{/* The footer sits over the card's overlay button, so a click here opens the card too. */}
				<div
					className="pointer-events-auto relative z-10 flex min-w-0 flex-1 cursor-pointer items-center gap-2"
					data-workflow-footer=""
					onClick={onClick}
				>
					{spec.agent ? <AgentAvatar className="size-[18px]" decorative provider={spec.agent} /> : <LetterAvatar letter={letter} />}
					<span className="min-w-0 flex-1 break-words" data-workflow-footer-line="">
						{lead}
						{lead && model ? " · " : null}
						{model ? <span className="font-mono">{model}</span> : null}
					</span>
				</div>
			</TooltipTrigger>
			<TooltipContent>{full}</TooltipContent>
		</Tooltip>
	);
}
