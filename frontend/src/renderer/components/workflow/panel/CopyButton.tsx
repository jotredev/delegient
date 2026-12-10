import { useTranslation } from "react-i18next";
import { Copy } from "@/components/app-icons";
import { editorHandoffErrorMessage } from "../../../hooks/useEditorHandoff";
import { useUiStore } from "../../../stores/ui-store";
import { Button } from "../../ui/button";
import { Tooltip, TooltipContent, TooltipTrigger } from "../../ui/tooltip";

/** Copies a text to the clipboard: an icon button with a tooltip and the app's «copiado» toast. */
export function CopyButton({ text, label, className }: { text: string; label?: string; className?: string }) {
	const { t } = useTranslation();
	const showGlobalToast = useUiStore((state) => state.showGlobalToast);
	const name = label ?? t("workflow.panel.copy");
	const copy = async () => {
		try {
			await navigator.clipboard.writeText(text);
			showGlobalToast(t("terminal.copiedToClipboard"), undefined, { tone: "success", placement: "bottom-center", dedupeKey: "workflow-panel-copied" });
		} catch (error) {
			showGlobalToast(t("workflow.panel.copy"), editorHandoffErrorMessage(error) ?? undefined, "error");
		}
	};
	return (
		<Tooltip>
			<TooltipTrigger asChild>
				<Button aria-label={name} className={className} onClick={() => void copy()} size="icon-xs" type="button" variant="quiet">
					<Copy aria-hidden="true" className="size-icon-sm" />
				</Button>
			</TooltipTrigger>
			<TooltipContent>{name}</TooltipContent>
		</Tooltip>
	);
}
