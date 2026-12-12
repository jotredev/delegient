import { useTranslation } from "react-i18next";
import { ExternalLink } from "@/components/app-icons";
import { aoBridge } from "../../../lib/bridge";
import { useUiStore } from "../../../stores/ui-store";
import { Button } from "../../ui/button";

/** Opens a URL in the system browser, telling the person when that fails. */
export function useOpenExternal() {
	const { t } = useTranslation();
	const showGlobalToast = useUiStore((state) => state.showGlobalToast);
	return (url: string) => {
		aoBridge.app.openExternal(url).catch((error: unknown) => {
			showGlobalToast(t("workflow.panel.openOnGithub"), error instanceof Error ? error.message : undefined, "error");
		});
	};
}

/** A link-styled action that opens an external page, with the external icon. */
export function ExternalButton({ url, children, className }: { url: string; children: string; className?: string }) {
	const open = useOpenExternal();
	return (
		<Button className={`gap-1.5 ${className ?? ""}`} onClick={() => open(url)} size="sm" variant="link">
			<ExternalLink aria-hidden="true" className="size-3.5" />
			{children}
		</Button>
	);
}
