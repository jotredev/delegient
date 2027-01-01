import type { components } from "../../api/schema";
import { appI18n } from "../i18n";
import { useUiStore } from "../stores/ui-store";

type Notice = components["schemas"]["ShellTerminalNotice"];

/** Tells the person what a copy's terminal could not be given when it opened. */
export function showShellTerminalNotice(notice: Notice | undefined): void {
	if (!notice) return;
	const show = (title: string, body?: string) => useUiStore.getState().showGlobalToast(title, body, "info");
	if (notice.envFilesSkipped) show(appI18n.t("terminal.notice.envSkippedTitle"), appI18n.t("terminal.notice.envSkippedBody"));
	// The settings list the files as too large; the host's explanation would be wrong here.
	if (notice.envFilesTooLarge) show(appI18n.t("terminal.notice.envSkippedTitle"));
	if (notice.portsNotMoved) show(appI18n.t("terminal.notice.portsNotMovedTitle"), appI18n.t("terminal.notice.portsNotMovedBody"));
	if (notice.busyPorts?.length) {
		show(appI18n.t("terminal.notice.busyPortsTitle", { ports: notice.busyPorts.join(", ") }), appI18n.t("terminal.notice.busyPortsBody"));
	}
}
