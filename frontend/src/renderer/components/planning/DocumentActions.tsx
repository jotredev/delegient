import { useTranslation } from "react-i18next";
import { Copy, Download, FolderOpen, SquareArrowOutUpRight } from "@/components/app-icons";
import { aoBridge } from "../../lib/bridge";
import { isMacPlatform } from "../../lib/platform";
import { useUiStore } from "../../stores/ui-store";
import { Button } from "../ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuLabel, DropdownMenuSeparator, DropdownMenuTrigger } from "../ui/dropdown-menu";
import type { PlanningDocumentRequest } from "../../../shared/planning-document";

/** "Download or open": the document as it reads, outside the app. */
export function DocumentActions({ ideaId, title, content }: { ideaId: string; title: string; content: string }) {
	const { t } = useTranslation();
	const failed = (error: unknown) => {
		useUiStore.getState().showGlobalToast(t("planning.chat.actionFailed"), error instanceof Error ? error.message : String(error), "error");
	};
	const run = (action: PlanningDocumentRequest["action"]) => {
		void aoBridge.planningDocument({ action, ideaId, title, content }).catch(failed);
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
				<DropdownMenuItem onSelect={() => void aoBridge.clipboard.writeText(content).catch(failed)}><Copy aria-hidden="true" />{t("planning.chat.copyMarkdown")}</DropdownMenuItem>
				<DropdownMenuItem onSelect={() => run("reveal")}><FolderOpen aria-hidden="true" />{t(isMacPlatform() ? "planning.chat.showInFinder" : "planning.chat.showInFileManager")}</DropdownMenuItem>
				<DropdownMenuSeparator />
				<DropdownMenuLabel className="text-caption font-normal tracking-normal text-muted-foreground">{t("planning.chat.copyNotice")}</DropdownMenuLabel>
			</DropdownMenuContent>
		</DropdownMenu>
	);
}
