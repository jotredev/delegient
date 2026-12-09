import { useTranslation } from "react-i18next";
import { Ellipsis, ExternalLink, FileText, MessageSquare } from "@/components/app-icons";
import { aoBridge } from "../../lib/bridge";
import { useUiStore } from "../../stores/ui-store";
import { Button } from "../ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "../ui/dropdown-menu";
import { Tooltip, TooltipContent, TooltipTrigger } from "../ui/tooltip";

const iconClass = "size-icon-sm shrink-0";

/** The orchestrator card's «⋯» actions: back to the chat, what was asked, the issue on GitHub. */
export function WorkflowIssueMenu({ issueUrl, onGoToChat, onViewRequest, tabbable = true }: {
	tabbable?: boolean;
	issueUrl: string;
	onGoToChat: () => void;
	onViewRequest: () => void;
}) {
	const { t } = useTranslation();
	const showGlobalToast = useUiStore((state) => state.showGlobalToast);
	const label = t("workflow.issue.more");
	const openIssue = () => {
		if (!issueUrl) return;
		aoBridge.app.openExternal(issueUrl).catch((error: unknown) => {
			showGlobalToast(t("workflow.issue.openGithub"), error instanceof Error ? error.message : undefined, "error");
		});
	};
	return (
		<DropdownMenu>
			<Tooltip>
				<TooltipTrigger asChild>
					<DropdownMenuTrigger asChild>
						<Button
							aria-label={label}
							// The card's overlay button sits under this one; a press here is the menu's, not the card's.
							onClick={(event) => event.stopPropagation()}
							size="icon-xs"
							tabIndex={tabbable ? 0 : -1}
							variant="ghost"
						>
							<Ellipsis aria-hidden="true" className={iconClass} />
						</Button>
					</DropdownMenuTrigger>
				</TooltipTrigger>
				<TooltipContent>{label}</TooltipContent>
			</Tooltip>
			<DropdownMenuContent align="end">
				<DropdownMenuItem onSelect={onGoToChat}>
					<MessageSquare aria-hidden="true" className={iconClass} />
					{t("workflow.issue.goToChat")}
				</DropdownMenuItem>
				<DropdownMenuItem onSelect={onViewRequest}>
					<FileText aria-hidden="true" className={iconClass} />
					{t("workflow.issue.viewRequest")}
				</DropdownMenuItem>
				<DropdownMenuItem disabled={!issueUrl} onSelect={openIssue}>
					<ExternalLink aria-hidden="true" className={iconClass} />
					{t("workflow.issue.openGithub")}
				</DropdownMenuItem>
			</DropdownMenuContent>
		</DropdownMenu>
	);
}
