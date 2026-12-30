import { useTranslation } from "react-i18next";
import { Copy, Download, FolderOpen, SquareArrowOutUpRight } from "@/components/app-icons";
import { aoBridge } from "../../lib/bridge";
import { isMacPlatform } from "../../lib/platform";
import { useUiStore } from "../../stores/ui-store";
import { Button } from "../ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuLabel, DropdownMenuSeparator, DropdownMenuTrigger } from "../ui/dropdown-menu";
import type { PlanningDocumentRequest } from "../../../shared/planning-document";
import type { PlanningIdeaDetail } from "./usePlanning";

/** "Download or open": the document as it reads, outside the app. */
export function DocumentActions({ idea }: { idea: PlanningIdeaDetail }) {
	const { t } = useTranslation();
	const failed = (error: unknown) => {
		useUiStore.getState().showGlobalToast(t("planning.chat.actionFailed"), error instanceof Error ? error.message : String(error), "error");
	};
	const run = (action: PlanningDocumentRequest["action"]) => {
		void aoBridge.planningDocument({ action, ideaId: idea.id, title: idea.title, content: idea.document }).catch(failed);
	};
	return (
		<DropdownMenu>
			<DropdownMenuTrigger asChild>
				<Button type="button" variant="outline" size="sm">
					<Download aria-hidden="true" />
					{t("planning.chat.downloadOrOpen")}
				</Button>
			</DropdownMenuTrigger>
			<DropdownMenuContent align="end" className="w-56">
				<DropdownMenuItem onSelect={() => run("save")}><Download aria-hidden="true" />{t("planning.chat.download")}</DropdownMenuItem>
				<DropdownMenuItem onSelect={() => run("open")}><SquareArrowOutUpRight aria-hidden="true" />{t("planning.chat.openInApp")}</DropdownMenuItem>
				<DropdownMenuItem onSelect={() => void aoBridge.clipboard.writeText(idea.document).catch(failed)}><Copy aria-hidden="true" />{t("planning.chat.copyMarkdown")}</DropdownMenuItem>
				<DropdownMenuItem onSelect={() => run("reveal")}><FolderOpen aria-hidden="true" />{t(isMacPlatform() ? "planning.chat.showInFinder" : "planning.chat.showInFileManager")}</DropdownMenuItem>
				<DropdownMenuSeparator />
				<DropdownMenuLabel className="text-caption font-normal tracking-normal text-muted-foreground">{t("planning.chat.copyNotice")}</DropdownMenuLabel>
			</DropdownMenuContent>
		</DropdownMenu>
	);
}
