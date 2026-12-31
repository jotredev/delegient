import { useNavigate, useParams } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";
import { FileText } from "@/components/app-icons";
import { noDragStyle } from "../PageTopbar";
import { TabCloseButton, TerminalTabFrame } from "../TerminalTabFrame";
import { usePlanningIdea } from "./usePlanning";

/** Planning's tabs in the top bar: the panel, and the document open beside it. */
export function PlanningTabs({ projectId }: { projectId: string }) {
	const { t } = useTranslation();
	const navigate = useNavigate();
	const { ideaId } = useParams({ strict: false });
	const title = t("planning.common.title");
	const openPanel = () => void navigate({ to: "/projects/$projectId/planning", params: { projectId } });
	return (
		<div role="tablist" data-tab-strip="" className="flex h-full min-w-0 items-stretch *:min-w-0" style={noDragStyle}>
			<TerminalTabFrame
				active={!ideaId}
				label={title}
				buttonProps={{ "aria-selected": !ideaId, onClick: openPanel, role: "tab", type: "button" }}
			/>
			{ideaId ? <DocumentTab ideaId={ideaId} onClose={openPanel} /> : null}
		</div>
	);
}

function DocumentTab({ ideaId, onClose }: { ideaId: string; onClose: () => void }) {
	const { t } = useTranslation();
	const idea = usePlanningIdea(ideaId).data;
	if (!idea) return null;
	const name = `${idea.title}.md`;
	return (
		<TerminalTabFrame
			active
			wide="session"
			actionInline
			icon={<FileText aria-hidden="true" className="size-icon-sm shrink-0" />}
			label={name}
			action={<TabCloseButton label={t("files.closeTab", { name })} onClose={onClose} />}
			onClose={onClose}
			buttonProps={{ "aria-selected": true, role: "tab", title: name, type: "button" }}
		/>
	);
}
